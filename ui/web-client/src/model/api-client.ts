const AUTH_TOKEN_STORAGE_KEY = 'wapty-auth-token';

let memoryAuthToken = '';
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

export function getAuthToken(): string {
  if (memoryAuthToken) {
    return memoryAuthToken;
  }
  if (typeof window === 'undefined') {
    return '';
  }
  try {
    return (window.sessionStorage.getItem(AUTH_TOKEN_STORAGE_KEY) || '').trim();
  } catch {
    return '';
  }
}

export function setAuthToken(token: string): void {
  const trimmed = token.trim();
  memoryAuthToken = trimmed;
  if (typeof window === 'undefined') {
    return;
  }
  try {
    if (trimmed) {
      window.sessionStorage.setItem(AUTH_TOKEN_STORAGE_KEY, trimmed);
    } else {
      window.sessionStorage.removeItem(AUTH_TOKEN_STORAGE_KEY);
    }
  } catch {
    // ignore storage errors
  }
}

export function initAuthTokenFromURL(): string {
  if (typeof window === 'undefined') {
    return '';
  }
  try {
    const url = new URL(window.location.href);
    const token = (url.searchParams.get('token') || '').trim();
    if (token) {
      setAuthToken(token);
      url.searchParams.delete('token');
      window.history.replaceState(null, '', url.toString());
      return token;
    }
  } catch {
    // ignore URL/history errors
  }
  return getAuthToken();
}

export function withAuthQuery(url: URL): URL {
  const next = new URL(url.toString());
  const token = getAuthToken();
  if (token) {
    next.searchParams.set('token', token);
  }
  return next;
}

export function withAuthPath(path: string): string {
  const token = getAuthToken();
  if (!token) {
    return path;
  }
  const sep = path.includes('?') ? '&' : '?';
  return `${path}${sep}token=${encodeURIComponent(token)}`;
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
