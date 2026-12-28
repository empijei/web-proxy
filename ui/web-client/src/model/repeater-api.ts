import { RemoteJSONEndpoint } from './api-client-json.js';
import { API_PATH } from './history-api.js';

export const REPEATER_PATH = `${API_PATH}/repeater`;
export const REPEATER_TABS_PATH = `${REPEATER_PATH}/tabs`;
export const REPEATER_CREATE_TAB_PATH = `${REPEATER_TABS_PATH}/create`;
export const REPEATER_UPDATE_TAB_PATH = `${REPEATER_TABS_PATH}/update`;
export const REPEATER_DELETE_TAB_PATH = `${REPEATER_TABS_PATH}/delete`;
export const REPEATER_HISTORY_PATH = `${REPEATER_PATH}/history`;
export const REPEATER_SEND_PATH = `${REPEATER_PATH}/send`;

export interface RepeaterTab {
  ID: number;
  Name: string;
  Scheme: string;
  Host: string;
  Port: number;
  RawRequest: string;
  SourceRoundTripID: number;
  CreatedAt: string;
}

export interface RepeaterExchange {
  ID: number;
  TabID: number;
  Scheme: string;
  Host: string;
  Port: number;
  RawRequest: string;
  RawResponse: string;
  StatusCode: number;
  DurationMS: number;
  ResponseBytes: number;
  HistoryRoundTripID: number;
  SentAt: string;
}

export interface RepeaterCreateTabRequest {
  Name?: string;
  Scheme?: string;
  Host?: string;
  Port?: number;
  RawRequest?: string;
  SourceRoundTripID?: number;
}

export interface RepeaterUpdateTabRequest {
  ID: number;
  Name?: string;
  Scheme?: string;
  Host?: string;
  Port?: number;
  RawRequest?: string;
}

export interface RepeaterSendRequest {
  TabID: number;
  Scheme: string;
  Host: string;
  Port: number;
  RawRequest: string;
  FollowRedirects: boolean;
  KeepContentLength: boolean;
  RecordInHistory: boolean;
  TimeoutMS?: number;
}

export interface RepeaterSendResponse {
  Exchange: RepeaterExchange;
  Tab: RepeaterTab;
}

export const listRepeaterTabs = RemoteJSONEndpoint<
  { Tabs: RepeaterTab[] },
  Record<string, never>
>('GET', '', REPEATER_TABS_PATH);

export const createRepeaterTab = RemoteJSONEndpoint<
  { Tab: RepeaterTab },
  RepeaterCreateTabRequest
>('POST', '', REPEATER_CREATE_TAB_PATH);

export const updateRepeaterTab = RemoteJSONEndpoint<
  { Tab: RepeaterTab },
  RepeaterUpdateTabRequest
>('POST', '', REPEATER_UPDATE_TAB_PATH);

export const deleteRepeaterTab = RemoteJSONEndpoint<
  Record<string, never>,
  { ID: number }
>('POST', '', REPEATER_DELETE_TAB_PATH);

export const listRepeaterHistory = RemoteJSONEndpoint<
  { Exchanges: RepeaterExchange[] },
  { TabID: number }
>('GET', '', REPEATER_HISTORY_PATH);

export const sendRepeaterRequest = RemoteJSONEndpoint<
  RepeaterSendResponse,
  RepeaterSendRequest
>('POST', '', REPEATER_SEND_PATH);
