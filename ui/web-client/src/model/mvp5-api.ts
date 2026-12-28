import { RemoteJSONEndpoint } from './api-client-json.js';
import { API_PATH } from './history-api.js';

export const REWRITE_LIST_PATH = `${API_PATH}/rewrite/rules`;
export const REWRITE_ADD_PATH = `${REWRITE_LIST_PATH}/add`;
export const REWRITE_TOGGLE_PATH = `${REWRITE_LIST_PATH}/toggle`;
export const REWRITE_DELETE_PATH = `${REWRITE_LIST_PATH}/delete`;

export const FUZZER_START_PATH = `${API_PATH}/fuzzer/start`;
export const FUZZER_RUN_PATH = `${API_PATH}/fuzzer/run`;
export const FUZZER_WORDLISTS_PATH = `${API_PATH}/fuzzer/wordlists`;

export const HISTORY_SITEMAP_PATH = `${API_PATH}/history/sitemap`;
export const SESSION_INFO_PATH = `${API_PATH}/session`;
export const EXPORT_HAR_PATH = `${API_PATH}/export/har`;
export const EXPORT_REPORT_PATH = `${API_PATH}/export/report.md`;

export interface RewriteRule {
  ID: number;
  Enabled: boolean;
  Phase: 'request' | 'response';
  Target: 'header' | 'body';
  IsRegex: boolean;
  MatchPattern: string;
  Replacement: string;
  Comment: string;
}

export interface RewriteAddRequest {
  Phase: 'request' | 'response';
  Target: 'header' | 'body';
  IsRegex: boolean;
  MatchPattern: string;
  Replacement: string;
  Comment: string;
}

export interface FuzzerRunRequest {
  Scheme: string;
  Host: string;
  Port: number;
  RawRequest: string;
  Payloads?: string[];
  Wordlist?: string;
  RangeStart?: number;
  RangeEnd?: number;
  Concurrency?: number;
  MaxRequestsPerSec?: number;
  FollowRedirects?: boolean;
  EnforceScope?: boolean;
}

export interface FuzzerStartResponse {
  RunID: string;
}

export interface FuzzerStreamRequest {
  RunID: string;
}

export interface FuzzerResult {
  Index: number;
  Total: number;
  Payload: string;
  StatusCode: number;
  ResponseBytes: number;
  DurationMS: number;
  LengthDelta: number;
  Interesting: boolean;
  RawResponse: string;
  Error: string;
}

export interface FuzzerWordlistInfo {
  Name: string;
  Count: number;
}

export interface SitemapEndpoint {
  Scheme: string;
  Host: string;
  Path: string;
  Methods: string[];
  StatusCodes: number[];
  QueryParams: string[];
  Count: number;
  LastSeenID: number;
  ContentTypes: string[];
  HasEditedData: boolean;
}

export interface HistorySitemapResponse {
  Hosts: string[];
  Endpoints: SitemapEndpoint[];
}

export interface SessionInfoResponse {
  ProjectName: string;
  DBPath: string;
  Projects: string[];
  ProxyAddr?: string;
  CASPKIHash?: string;
  AuthRequired?: boolean;
}

export const listRewriteRules = RemoteJSONEndpoint<
  { Rules: RewriteRule[] },
  Record<string, never>
>('GET', '', REWRITE_LIST_PATH);

export const addRewriteRule = RemoteJSONEndpoint<
  { Rule: RewriteRule },
  RewriteAddRequest
>('POST', '', REWRITE_ADD_PATH);

export const toggleRewriteRule = RemoteJSONEndpoint<
  Record<string, never>,
  { ID: number; Enabled: boolean }
>('POST', '', REWRITE_TOGGLE_PATH);

export const deleteRewriteRule = RemoteJSONEndpoint<
  Record<string, never>,
  { ID: number }
>('POST', '', REWRITE_DELETE_PATH);

export const listFuzzerWordlists = RemoteJSONEndpoint<
  { Wordlists: FuzzerWordlistInfo[] },
  Record<string, never>
>('GET', '', FUZZER_WORDLISTS_PATH);

export const startFuzzerRun = RemoteJSONEndpoint<
  FuzzerStartResponse,
  FuzzerRunRequest
>('POST', '', FUZZER_START_PATH);

export const fetchSitemap = RemoteJSONEndpoint<
  HistorySitemapResponse,
  { Host?: string; InScopeOnly?: boolean }
>('GET', '', HISTORY_SITEMAP_PATH);

export const fetchSessionInfo = RemoteJSONEndpoint<
  SessionInfoResponse,
  Record<string, never>
>('GET', '', SESSION_INFO_PATH);
