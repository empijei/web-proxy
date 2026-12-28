import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
export const REPO_ROOT = path.resolve(__dirname, '..');
export const WAPTY_BIN = path.join(__dirname, '.tmp', 'wapty');

export default async function globalSetup(): Promise<void> {
  fs.mkdirSync(path.dirname(WAPTY_BIN), { recursive: true });
  execFileSync('go', ['build', '-o', WAPTY_BIN, './cmd/wapty'], {
    cwd: REPO_ROOT,
    stdio: 'inherit',
  });
}
