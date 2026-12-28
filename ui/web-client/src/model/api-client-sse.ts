import { ReactiveController, ReactiveControllerHost } from 'lit';
import { withAuthQuery } from './api-client.js';

export type SSEStatus = 'idle' | 'connecting' | 'open' | 'error' | 'closed';

export interface SSEOptions<ResponseT> {
  onValue?: (val: ResponseT) => void;
  onError?: (err: Error) => void;
  autoConnect?: boolean;
}

export class SSEController<ResponseT, RequestT> implements ReactiveController {
  private readonly url: URL;

  private eventSource?: EventSource;

  private readonly onValue?: (val: ResponseT) => void;

  private readonly onError?: (err: Error) => void;

  private readonly autoConnect: boolean;

  public status: SSEStatus = 'idle';

  public value?: ResponseT;

  public err?: Error;

  constructor(
    private readonly host: ReactiveControllerHost,
    origin: string,
    path: string,
    req: RequestT,
    options: SSEOptions<ResponseT> = {},
  ) {
    this.host.addController(this);
    this.url = new URL(path, origin || window.location.origin);
    this.url.searchParams.set('srpc', JSON.stringify(req));
    this.onValue = options.onValue;
    this.onError = options.onError;
    this.autoConnect = options.autoConnect ?? true;
  }

  hostConnected() {
    if (this.autoConnect) {
      this.connect();
    }
  }

  hostDisconnected() {
    this.disconnect();
  }

  connect() {
    if (this.eventSource || typeof EventSource === 'undefined') {
      return;
    }
    this.status = 'connecting';
    this.err = undefined;
    this.host.requestUpdate();

    this.eventSource = new EventSource(withAuthQuery(this.url));
    this.eventSource.onopen = () => {
      this.status = 'open';
      this.err = undefined;
      this.host.requestUpdate();
    };
    this.eventSource.addEventListener('val', event => {
      try {
        const parsed = JSON.parse((event as MessageEvent).data) as ResponseT;
        this.value = parsed;
        this.status = 'open';
        this.onValue?.(parsed);
      } catch (e) {
        const parseErr =
          e instanceof Error ? e : new Error('Failed to parse SSE event');
        this.err = parseErr;
        this.onError?.(parseErr);
      }
      this.host.requestUpdate();
    });
    this.eventSource.addEventListener('err', event => {
      const msg = (event as MessageEvent).data || 'Stream error';
      this.err = new Error(String(msg));
      this.status = 'error';
      this.onError?.(this.err);
      this.host.requestUpdate();
    });
    this.eventSource.onerror = () => {
      this.status = 'error';
      this.err = new Error('Connection lost (reconnecting...)');
      this.onError?.(this.err);
      this.host.requestUpdate();
    };
  }

  disconnect() {
    if (!this.eventSource) {
      return;
    }
    this.eventSource.close();
    this.eventSource = undefined;
    this.status = 'closed';
  }
}
