import { RemoteJSONEndpoint } from './api-client-json.js';
import { API_PATH } from './history-api.js';

export const INTERCEPT_PATH = `${API_PATH}/intercept`;
export const INTERCEPT_EVENTS_PATH = `${INTERCEPT_PATH}/events`;
export const INTERCEPT_STATE_PATH = `${INTERCEPT_PATH}/state`;
export const INTERCEPT_CONFIG_PATH = `${INTERCEPT_PATH}/config`;
export const INTERCEPT_RESOLVE_PATH = `${INTERCEPT_PATH}/resolve`;
export const INTERCEPT_FORWARD_ALL_PATH = `${INTERCEPT_PATH}/forward-all`;
export const INTERCEPT_RULE_ADD_PATH = `${INTERCEPT_PATH}/rules/add`;
export const INTERCEPT_RULE_DELETE_PATH = `${INTERCEPT_PATH}/rules/delete`;
export const INTERCEPT_RULE_TOGGLE_PATH = `${INTERCEPT_PATH}/rules/toggle`;

export type InterceptPhase = 'request' | 'response' | 'both';
export type InterceptAction = 'forward' | 'drop';

export interface BreakpointRule {
  ID: number;
  Enabled: boolean;
  Phase: InterceptPhase;
  InScopeOnly: boolean;
  Method: string;
  HostPattern: string;
  PathPrefix: string;
  ContentType: string;
}

export interface InterceptPendingItem {
  ID: number;
  RoundTripID: number;
  Phase: 'request' | 'response';
  Scheme: string;
  Host: string;
  Method: string;
  PathAndQuery: string;
  StatusCode: number;
  Raw: string;
  StartedAt: string;
}

export interface InterceptState {
  Version: number;
  Enabled: boolean;
  InterceptRequests: boolean;
  InterceptResponses: boolean;
  InScopeOnly: boolean;
  Pending: InterceptPendingItem[];
  Rules: BreakpointRule[];
}

export interface InterceptConfigRequest {
  Enabled: boolean;
  InterceptRequests: boolean;
  InterceptResponses: boolean;
  InScopeOnly: boolean;
}

export interface InterceptResolveRequest {
  ID: number;
  Action: InterceptAction;
  EditedRaw?: string;
  KeepContentLength?: boolean;
}

export interface InterceptForwardAllResponse {
  Forwarded: number;
}

export interface InterceptRuleAddRequest {
  Phase: InterceptPhase;
  InScopeOnly: boolean;
  Method: string;
  HostPattern: string;
  PathPrefix: string;
  ContentType: string;
}

export const getInterceptState = RemoteJSONEndpoint<
  InterceptState,
  Record<string, never>
>('GET', '', INTERCEPT_STATE_PATH);

export const setInterceptConfig = RemoteJSONEndpoint<
  InterceptState,
  InterceptConfigRequest
>('POST', '', INTERCEPT_CONFIG_PATH);

export const resolveInterceptItem = RemoteJSONEndpoint<
  Record<string, never>,
  InterceptResolveRequest
>('POST', '', INTERCEPT_RESOLVE_PATH);

export const forwardAllIntercept = RemoteJSONEndpoint<
  InterceptForwardAllResponse,
  Record<string, never>
>('POST', '', INTERCEPT_FORWARD_ALL_PATH);

export const addBreakpointRule = RemoteJSONEndpoint<
  InterceptState,
  InterceptRuleAddRequest
>('POST', '', INTERCEPT_RULE_ADD_PATH);

export const deleteBreakpointRule = RemoteJSONEndpoint<
  InterceptState,
  { ID: number }
>('POST', '', INTERCEPT_RULE_DELETE_PATH);

export const toggleBreakpointRule = RemoteJSONEndpoint<
  InterceptState,
  { ID: number; Enabled: boolean }
>('POST', '', INTERCEPT_RULE_TOGGLE_PATH);
