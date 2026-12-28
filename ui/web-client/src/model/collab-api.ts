import { RemoteJSONEndpoint } from './api-client-json.js';
import { API_PATH } from './history-api.js';

export const ANNOTATIONS_PATH = `${API_PATH}/annotations`;
export const ANNOTATIONS_EVENTS_PATH = `${ANNOTATIONS_PATH}/events`;
export const ANNOTATIONS_UPSERT_PATH = `${ANNOTATIONS_PATH}/upsert`;
export const ANNOTATIONS_DELETE_PATH = `${ANNOTATIONS_PATH}/delete`;

export const FINDINGS_PATH = `${API_PATH}/findings`;
export const FINDINGS_EVENTS_PATH = `${FINDINGS_PATH}/events`;
export const FINDINGS_CREATE_PATH = `${FINDINGS_PATH}/create`;
export const FINDINGS_UPDATE_PATH = `${FINDINGS_PATH}/update`;
export const FINDINGS_DELETE_PATH = `${FINDINGS_PATH}/delete`;

export const AGENT_GUARDRAILS_PATH = `${API_PATH}/agent/guardrails`;
export const AGENT_GUARDRAILS_SET_PATH = `${AGENT_GUARDRAILS_PATH}/set`;
export const MCP_PATH = '/mcp';

export type FindingSeverity = 'critical' | 'high' | 'medium' | 'low' | 'info';
export type FindingStatus = 'open' | 'confirmed' | 'false_positive';

export interface Annotation {
  RoundTripID: number;
  Tags: string[];
  Note: string;
  Color: string;
  Author: string;
  UpdatedAt: string;
}

export interface AnnotationsSnapshot {
  Version: number;
  Annotations: Annotation[];
}

export interface AnnotationUpsertRequest {
  RoundTripID: number;
  Tags: string[];
  Note: string;
  Color: string;
  Author?: string;
}

export interface Finding {
  ID: number;
  Title: string;
  Severity: FindingSeverity;
  Status: FindingStatus;
  Summary: string;
  EvidenceIDs: number[];
  ReproRequest: string;
  Author: string;
  CreatedAt: string;
  UpdatedAt: string;
}

export interface FindingsSnapshot {
  Version: number;
  Findings: Finding[];
}

export interface FindingCreateRequest {
  Title: string;
  Severity: FindingSeverity;
  Status?: FindingStatus;
  Summary?: string;
  EvidenceIDs?: number[];
  ReproRequest?: string;
  Author?: string;
}

export interface FindingUpdateRequest {
  ID: number;
  Title?: string;
  Severity?: FindingSeverity;
  Status?: FindingStatus;
  Summary?: string;
  EvidenceIDs?: number[];
  ReproRequest?: string;
}

export interface AgentGuardrails {
  ActiveRequestsEnabled: boolean;
  EnforceScope: boolean;
  MaxRequestsPerMin: number;
  RequireApprovalForMutating: boolean;
}

export const listAnnotations = RemoteJSONEndpoint<
  AnnotationsSnapshot,
  Record<string, never>
>('GET', '', ANNOTATIONS_PATH);

export const upsertAnnotation = RemoteJSONEndpoint<
  { Annotation: Annotation },
  AnnotationUpsertRequest
>('POST', '', ANNOTATIONS_UPSERT_PATH);

export const deleteAnnotation = RemoteJSONEndpoint<
  Record<string, never>,
  { RoundTripID: number }
>('POST', '', ANNOTATIONS_DELETE_PATH);

export const listFindings = RemoteJSONEndpoint<
  FindingsSnapshot,
  Record<string, never>
>('GET', '', FINDINGS_PATH);

export const createFinding = RemoteJSONEndpoint<
  { Finding: Finding },
  FindingCreateRequest
>('POST', '', FINDINGS_CREATE_PATH);

export const updateFinding = RemoteJSONEndpoint<
  { Finding: Finding },
  FindingUpdateRequest
>('POST', '', FINDINGS_UPDATE_PATH);

export const deleteFinding = RemoteJSONEndpoint<
  Record<string, never>,
  { ID: number }
>('POST', '', FINDINGS_DELETE_PATH);

export const getAgentGuardrails = RemoteJSONEndpoint<
  AgentGuardrails,
  Record<string, never>
>('GET', '', AGENT_GUARDRAILS_PATH);

export const setAgentGuardrails = RemoteJSONEndpoint<
  AgentGuardrails,
  AgentGuardrails
>('POST', '', AGENT_GUARDRAILS_SET_PATH);
