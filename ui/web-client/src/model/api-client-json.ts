import {
  HTTPError,
  getAuthToken,
  notifyAuthRequired,
} from './api-client.js';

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
    const headers: Record<string, string> = {};
    const token = getAuthToken();
    if (token) {
      headers.Authorization = `Bearer ${token}`;
    }

    if (stateChanging) {
      headers['Content-Type'] = 'application/json';
      response = await fetch(url, {
        method,
        body: params,
        headers,
        signal: sig,
      });
    } else {
      url.searchParams.set('srpc', params);
      response = await fetch(url, {
        method,
        headers,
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
