import { RemoteJSONEndpoint } from './api-client-json.js';

export const API_PATH = '/api';
export const CA_CERT_PATH = '/ca.crt';
export const HISTORY_TRAFFIC_PATH = `${API_PATH}/history/traffic`;
export const HISTORY_ENTRY_PATH = `${API_PATH}/history/entry`;
export const HISTORY_SEARCH_PATH = `${API_PATH}/history/search`;

export interface HistoryMetadataRequest {}

export interface HistoryMetadataResponse {
  ID: number;
  Scheme: string;
  Host: string;
  Method: string;
  PathAndQuery: string;
  StatusCode: number;
  ContentType: string;
  StartedAt: string;
  ProxyName: string;
  RequestEdited: boolean;
  ResponseEdited: boolean;
}

export interface HistoryEntryRequest {
  ID: number;
}

export interface HistoryEntryResponse {
  Metadata: HistoryMetadataResponse;
  OriginalRequest: string;
  EditedRequest: string;
  OriginalResponse: string;
  EditedResponse: string;
}

export interface HistorySearchRequest {
  Host?: string;
  Method?: string;
  StatusMin?: number;
  StatusMax?: number;
  ContentType?: string;
  Query?: string;
  InScopeOnly?: boolean;
  AfterID?: number;
  Limit?: number;
}

export interface HistorySearchResponse {
  Entries: HistoryMetadataResponse[];
  HasMore: boolean;
}

export const fetchHistoryEntry = RemoteJSONEndpoint<
  HistoryEntryResponse,
  HistoryEntryRequest
>('GET', '', HISTORY_ENTRY_PATH);

export const searchHistory = RemoteJSONEndpoint<
  HistorySearchResponse,
  HistorySearchRequest
>('GET', '', HISTORY_SEARCH_PATH);
