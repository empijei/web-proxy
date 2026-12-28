const AUTH_LOGIN_PATH = '/api/auth/login';
const AUTH_LOGOUT_PATH = '/api/auth/logout';
const authRequiredListeners = new Set<() => void>();

export class HTTPError extends Error {
  constructor(
    public readonly status: number,
    public readonly message: string,
  ) {
    super(message);
    this.name = 'HTTPError';
  }
}

export async function loginWithToken(token: string): Promise<void> {
  const trimmed = token.trim();
  if (!trimmed) {
    throw new HTTPError(400, 'Token is required');
  }
  const resp = await fetch(AUTH_LOGIN_PATH, {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ token: trimmed }),
  });
  if (!resp.ok) {
    const body = await resp.text();
    throw new HTTPError(
      resp.status,
      body.trim() || `HTTP ${resp.status} error`,
    );
  }
}

export async function logoutSession(): Promise<void> {
  await fetch(AUTH_LOGOUT_PATH, {
    method: 'POST',
    credentials: 'same-origin',
  });
}

export async function initAuthTokenFromURL(): Promise<boolean> {
  if (typeof window === 'undefined') {
    return false;
  }
  try {
    const url = new URL(window.location.href);
    const token = (url.searchParams.get('token') || '').trim();
    if (!token) {
      return false;
    }
    url.searchParams.delete('token');
    window.history.replaceState(null, '', url.toString());
    await loginWithToken(token);
    return true;
  } catch {
    return false;
  }
}

export function onAuthRequired(cb: () => void): () => void {
  authRequiredListeners.add(cb);
  return () => {
    authRequiredListeners.delete(cb);
  };
}

export function notifyAuthRequired(): void {
  for (const cb of authRequiredListeners) {
    cb();
  }
}
