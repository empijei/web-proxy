import { ChildProcess, spawn } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { WAPTY_BIN } from './global-setup.ts';

function getFreePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.unref();
    srv.on('error', reject);
    srv.listen(0, '127.0.0.1', () => {
      const addr = srv.address();
      if (!addr || typeof addr === 'string') {
        srv.close(() => reject(new Error('failed to allocate port')));
        return;
      }
      const { port } = addr;
      srv.close(err => (err ? reject(err) : resolve(port)));
    });
  });
}

async function waitForReady(uiURL: string, timeoutMs = 10_000): Promise<string> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`${uiURL}/ca.crt`);
      if (res.ok) {
        return await res.text();
      }
    } catch {
      // Server not ready yet.
    }
    await new Promise(r => setTimeout(r, 50));
  }
  throw new Error(`wapty UI at ${uiURL} did not become ready within ${timeoutMs}ms`);
}

export interface ProxiedRequestOptions {
  method?: string;
  path: string;
  headers?: Record<string, string>;
  body?: string;
}

export interface ProxiedResponse {
  statusCode: number;
  body: string;
}

export interface WaptyStartOptions {
  authToken?: string;
}

export class WaptySession {
  public readonly dataDir: string;
  public proxyPort = 0;
  public uiPort = 0;
  public targetPort = 0;
  public uiURL = '';
  public caCertPEM = '';
  public readonly authToken: string;

  private proc?: ChildProcess;
  private targetServer?: http.Server;
  private stderrBuf = '';

  private constructor(dataDir: string, authToken = '') {
    this.dataDir = dataDir;
    this.authToken = authToken;
  }

  static async start(opts: WaptyStartOptions = {}): Promise<WaptySession> {
    const dataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'wapty-e2e-'));
    const session = new WaptySession(dataDir, opts.authToken || '');
    await session.startTarget();
    await session.launchWapty();
    return session;
  }

  private async startTarget(): Promise<void> {
    this.targetServer = http.createServer((req, res) => {
      const chunks: Buffer[] = [];
      req.on('data', c => chunks.push(c));
      req.on('end', () => {
        const urlPath = req.url || '/';
        if (urlPath.startsWith('/api/widgets')) {
          res.writeHead(201, { 'Content-Type': 'application/json' });
          res.end(
            JSON.stringify({
              created: true,
              secret: 'e2e-body-needle',
              echo: Buffer.concat(chunks).toString('utf8'),
            }),
          );
          return;
        }
        if (urlPath.startsWith('/after-restart')) {
          res.writeHead(200, { 'Content-Type': 'text/plain' });
          res.end('restarted-ok');
          return;
        }
        if (urlPath.startsWith('/static/theme.css')) {
          res.writeHead(200, { 'Content-Type': 'text/css; charset=utf-8' });
          res.end('body { color: #0f172a; }');
          return;
        }
        if (urlPath.startsWith('/static/logo.png')) {
          res.writeHead(200, { 'Content-Type': 'image/png' });
          res.end('fake-png-bytes');
          return;
        }
        if (urlPath.startsWith('/static/bundle.js')) {
          res.writeHead(200, { 'Content-Type': 'application/javascript' });
          res.end('console.log("wapty-e2e");');
          return;
        }
        res.writeHead(200, { 'Content-Type': 'text/plain' });
        res.end(`ok:${urlPath}`);
      });
    });

    await new Promise<void>(resolve => {
      this.targetServer!.listen(0, '127.0.0.1', () => {
        const addr = this.targetServer!.address();
        if (addr && typeof addr !== 'string') {
          this.targetPort = addr.port;
        }
        resolve();
      });
    });
  }

  private async launchWapty(): Promise<void> {
    this.proxyPort = await getFreePort();
    this.uiPort = await getFreePort();
    this.uiURL = `http://127.0.0.1:${this.uiPort}`;
    this.stderrBuf = '';

    const args = [
      '-proxy-addr',
      `127.0.0.1:${this.proxyPort}`,
      '-ui-addr',
      `127.0.0.1:${this.uiPort}`,
      '-data-dir',
      this.dataDir,
    ];
    if (this.authToken) {
      args.push('-auth-token', this.authToken);
    }

    this.proc = spawn(WAPTY_BIN, args, { stdio: ['ignore', 'pipe', 'pipe'] });

    this.proc.stderr?.on('data', d => {
      this.stderrBuf += d.toString();
    });

    this.caCertPEM = await waitForReady(this.uiURL);
  }

  async sendProxiedRequest(opts: ProxiedRequestOptions): Promise<ProxiedResponse> {
    const method = opts.method || 'GET';
    const targetURL = `http://127.0.0.1:${this.targetPort}${opts.path}`;
    const bodyBuf = opts.body ? Buffer.from(opts.body, 'utf8') : undefined;
    const headers: Record<string, string> = {
      Host: `127.0.0.1:${this.targetPort}`,
      ...(opts.headers || {}),
    };
    if (bodyBuf) {
      headers['Content-Length'] = String(bodyBuf.length);
    }

    return new Promise((resolve, reject) => {
      const req = http.request(
        {
          host: '127.0.0.1',
          port: this.proxyPort,
          method,
          path: targetURL,
          headers,
        },
        res => {
          const chunks: Buffer[] = [];
          res.on('data', c => chunks.push(c));
          res.on('end', () => {
            resolve({
              statusCode: res.statusCode || 0,
              body: Buffer.concat(chunks).toString('utf8'),
            });
          });
        },
      );
      req.on('error', reject);
      if (bodyBuf) {
        req.write(bodyBuf);
      }
      req.end();
    });
  }

  async restart(): Promise<void> {
    await this.stopWapty();
    await this.launchWapty();
  }

  private async stopWapty(): Promise<void> {
    if (!this.proc) return;
    const p = this.proc;
    this.proc = undefined;
    if (p.exitCode !== null) return;

    await new Promise<void>(resolve => {
      const killTimer = setTimeout(() => {
        p.kill('SIGKILL');
      }, 5000);
      p.once('exit', () => {
        clearTimeout(killTimer);
        resolve();
      });
      p.kill('SIGTERM');
    });
  }

  async stop(): Promise<void> {
    await this.stopWapty();
    if (this.targetServer) {
      await new Promise<void>(resolve => this.targetServer!.close(() => resolve()));
      this.targetServer = undefined;
    }
    fs.rmSync(this.dataDir, { recursive: true, force: true });
  }
}
