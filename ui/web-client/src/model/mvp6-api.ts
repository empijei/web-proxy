import { RemoteJSONEndpoint } from './api-client-json.js';
import type { SessionInfoResponse } from './mvp5-api.js';

export const HISTORY_DIFF_PATH = '/api/history/diff';
export const SESSION_SWITCH_PATH = '/api/session/switch';
export const WS_LIST_PATH = '/api/ws/list';
export const WS_MESSAGES_PATH = '/api/ws/messages';

export interface HistoryDiffRequest {
  ID1: number;
  ID2: number;
  Variant?: 'original' | 'edited';
}

export interface HeaderDiffLine {
  Name: string;
  ValueA: string;
  ValueB: string;
  Kind: 'added' | 'removed' | 'changed';
}

export interface DiffLine {
  Kind: 'equal' | 'added' | 'removed';
  Text: string;
}

export interface HistoryDiffResponse {
  ID1: number;
  ID2: number;
  MethodA: string;
  MethodB: string;
  URLA: string;
  URLB: string;
  StatusA: number;
  StatusB: number;
  BodyBytesA: number;
  BodyBytesB: number;
  RequestHeaderDiffs: HeaderDiffLine[];
  ResponseHeaderDiffs: HeaderDiffLine[];
  RequestBodyDiff: DiffLine[];
  ResponseBodyDiff: DiffLine[];
  Truncated: boolean;
}

export interface WSMessage {
  ID: number;
  StreamID: string;
  Host: string;
  Path: string;
  Direction: string;
  Opcode: string;
  Payload: string;
  PayloadSize: number;
  IsBinary: boolean;
  Timestamp: string;
}

export interface WSListRequest {
  Host?: string;
  Limit?: number;
}

export interface WSListResponse {
  Messages: WSMessage[];
}

export const diffHistoryEntries = RemoteJSONEndpoint<
  HistoryDiffResponse,
  HistoryDiffRequest
>('GET', '', HISTORY_DIFF_PATH);

export const switchProjectSession = RemoteJSONEndpoint<
  SessionInfoResponse,
  { ProjectName: string }
>('POST', '', SESSION_SWITCH_PATH);

export const listWSMessages = RemoteJSONEndpoint<WSListResponse, WSListRequest>(
  'GET',
  '',
  WS_LIST_PATH,
);
