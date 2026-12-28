import { HTTPError, notifyAuthRequired } from './api-client.js';

export { HTTPError };

export type ProcedureJSON<ResponseT, RequestT> = (
  req: RequestT,
  sig?: AbortSignal,
) => Promise<ResponseT>;

export function RemoteJSONEndpoint<ResponseT, RequestT>(
  method: string,
  origin: string,
  path: string,
): ProcedureJSON<ResponseT, RequestT> {
  const stateChanging = !(
    method === 'GET' ||
    method === 'HEAD' ||
    method === 'OPTIONS'
  );

  return async function (req: RequestT, sig?: AbortSignal): Promise<ResponseT> {
    const params = typeof req !== 'undefined' ? JSON.stringify(req) : '';
    let response: Response;
    const url = new URL(path, origin || window.location.origin);

    if (stateChanging) {
      response = await fetch(url, {
        method,
        body: params,
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        signal: sig,
      });
    } else {
      url.searchParams.set('srpc', params);
      response = await fetch(url, {
        method,
        credentials: 'same-origin',
        signal: sig,
      });
    }

    if (response.ok) {
      return response.json() as Promise<ResponseT>;
    }

    if (response.status === 401) {
      notifyAuthRequired();
    }

    const body = await response.text();
    throw new HTTPError(
      response.status,
      body.trim() || `HTTP ${response.status} error`,
    );
  };
}
