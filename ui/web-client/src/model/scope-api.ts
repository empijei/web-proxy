import { RemoteJSONEndpoint } from './api-client-json.js';
import { API_PATH } from './history-api.js';

export const SCOPE_PATH = `${API_PATH}/scope`;
export const SCOPE_LIST_PATH = `${SCOPE_PATH}/rules`;
export const SCOPE_ADD_PATH = `${SCOPE_PATH}/rules/add`;
export const SCOPE_DELETE_PATH = `${SCOPE_PATH}/rules/delete`;
export const SCOPE_TOGGLE_PATH = `${SCOPE_PATH}/rules/toggle`;
export const SCOPE_SETTINGS_PATH = `${SCOPE_PATH}/settings`;

export interface ScopeRule {
  ID: number;
  Enabled: boolean;
  Exclude: boolean;
  Scheme: string;
  HostPattern: string;
  PathPrefix: string;
}

export interface ScopeListResponse {
  Rules: ScopeRule[];
  RecordInScopeOnly: boolean;
  SkipStaticAssets: boolean;
}

export interface ScopeAddRequest {
  Exclude: boolean;
  Scheme: string;
  HostPattern: string;
  PathPrefix: string;
}

export interface ScopeAddResponse {
  Rule: ScopeRule;
}

export interface ScopeDeleteRequest {
  ID: number;
}

export interface ScopeToggleRequest {
  ID: number;
  Enabled: boolean;
}

export interface ScopeSettingsRequest {
  RecordInScopeOnly?: boolean;
  SkipStaticAssets?: boolean;
}

export interface ScopeSettingsResponse {
  RecordInScopeOnly: boolean;
  SkipStaticAssets: boolean;
}

export const listScope = RemoteJSONEndpoint<
  ScopeListResponse,
  Record<string, never>
>('GET', '', SCOPE_LIST_PATH);

export const addScopeRule = RemoteJSONEndpoint<
  ScopeAddResponse,
  ScopeAddRequest
>('POST', '', SCOPE_ADD_PATH);

export const deleteScopeRule = RemoteJSONEndpoint<
  Record<string, never>,
  ScopeDeleteRequest
>('POST', '', SCOPE_DELETE_PATH);

export const toggleScopeRule = RemoteJSONEndpoint<
  Record<string, never>,
  ScopeToggleRequest
>('POST', '', SCOPE_TOGGLE_PATH);

export const updateScopeSettings = RemoteJSONEndpoint<
  ScopeSettingsResponse,
  ScopeSettingsRequest
>('POST', '', SCOPE_SETTINGS_PATH);

function escapeRegex(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function stripPort(host: string): string {
  if (host.startsWith('[')) {
    const end = host.indexOf(']');
    return end !== -1 ? host.slice(1, end) : host;
  }
  const idx = host.lastIndexOf(':');
  return idx !== -1 ? host.slice(0, idx) : host;
}

export function matchHostPattern(pattern: string, host: string): boolean {
  const p = pattern.trim();
  if (!p) return true;
  if (p.startsWith('re:')) {
    try {
      return new RegExp(p.slice(3)).test(host);
    } catch {
      return false;
    }
  }
  const candidate = p.includes(':')
    ? host.toLowerCase()
    : stripPort(host).toLowerCase();
  const reStr = `^${escapeRegex(p.toLowerCase()).replace(/\\\*/g, '.*')}$`;
  return new RegExp(reStr).test(candidate);
}

function ruleMatches(
  rule: ScopeRule,
  scheme: string,
  host: string,
  pathAndQuery: string,
): boolean {
  if (rule.Scheme && rule.Scheme.toLowerCase() !== scheme.toLowerCase()) {
    return false;
  }
  if (!matchHostPattern(rule.HostPattern, host)) {
    return false;
  }
  const qIdx = pathAndQuery.indexOf('?');
  const reqPath = qIdx === -1 ? pathAndQuery : pathAndQuery.slice(0, qIdx);
  if (rule.PathPrefix && !reqPath.startsWith(rule.PathPrefix)) {
    return false;
  }
  return true;
}

export function isInScope(
  rules: ScopeRule[],
  scheme: string,
  host: string,
  pathAndQuery: string,
): boolean {
  let hasInclude = false;
  let matchedInclude = false;
  for (const r of rules) {
    if (!r.Enabled) continue;
    if (r.Exclude) {
      if (ruleMatches(r, scheme, host, pathAndQuery)) {
        return false;
      }
      continue;
    }
    hasInclude = true;
    if (!matchedInclude && ruleMatches(r, scheme, host, pathAndQuery)) {
      matchedInclude = true;
    }
  }
  if (!hasInclude) return true;
  return matchedInclude;
}
