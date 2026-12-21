// LoopForge payloads, limited to the fields the plugin reads. Shapes follow
// the interface contract v1.1, measured against a live LoopForge.

export type SessionId = string
export type ApprovalMode = 'confirm' | 'assisted' | 'auto'
export type ReferenceType = 'agent' | 'skill' | 'issue' | 'sop' | 'run' | 'repository'
export type ExecutionTarget = { pool: 'cloud' } | { pool: 'runner'; runnerId: string }

export interface Reference { type: ReferenceType; id: string; name?: string; projectId?: string }
export interface KnowledgeRef { connectorId: string; mode: 'all' | 'allowlist'; sources?: string[] }
export interface Engine { id: string; name: string; configured: boolean }
export interface Model { id: string; name?: string; family?: string; engine?: string; efforts?: string[] }

export interface ModelCatalogReply {
  engines?: Engine[]
  models?: Model[]
  defaultEfforts?: string[]
  preferences?: { executor?: string; model?: string; effort?: string; approval?: string }
}

/** A stored conversation attachment, as LoopForge's upload answers it. */
export interface Attachment { id: string; name: string; mimeType: string; size: number }

export interface Message {
  role: 'user' | 'assistant'
  content: string
  references?: Reference[]
  attachments?: (Partial<Attachment> & { id: string })[]
  model?: string
  speakerAgentId?: string
  generationId?: string
  createdAt?: string
  runIds?: string[]
  assets?: { kind: string; id: string; name?: string }[]
}

export interface Draft {
  tool: string
  path?: Record<string, unknown>
  query?: Record<string, unknown>
  body?: Record<string, unknown>
  auto?: boolean
  saved?: boolean
  savedResult?: unknown
  decision?: 'accepted' | 'declined' | 'muted' | 'expired' | 'rejected'
  proposal?: { timing?: string; expiresAt?: string }
  warnings?: string[]
  saveError?: string
  review?: { rationale?: string }
}

export interface Reply { message: string; drafts: Draft[] }

export interface Session {
  id: SessionId
  userId?: number
  title?: string
  projectId?: string
  knowledgeRefs?: KnowledgeRef[]
  executionTarget?: ExecutionTarget
  executor?: string
  shared?: boolean
  runId?: string
  workspaceRunId?: string
  ownWorkspaceRunIds?: string[]
  messages: Message[]
  bodyLocation?: string
  bodyVersion?: number
  historyRevision?: number
  updatedAt?: string
  [key: string]: unknown
}

export interface Activity { kind: string; text?: string; tool?: string; detail?: string; id?: string; at?: string }
export interface ActivityEvent { sequence: number; data: Activity }

export interface Generation {
  id: string
  sessionId: SessionId
  clientRequestId?: string
  status: 'running' | 'completed' | 'cancelled' | 'failed' | string
  stream?: { sequence: number; answer: string; activity: Activity[] }
  events: ActivityEvent[] | null
  reply?: Reply
  error?: string
}

export interface NativeApproval { id: string; tool: string; summary?: string; input?: unknown; createdAt: string; decision?: string }
export interface Project { id: string; name?: string }
export interface Runner { id: string; name?: string; status?: string; supportsConversation?: boolean; canUseInConversation?: boolean; lastSeenAt?: string }
export interface RunnerDefaults { runnerId?: string; cloudPool?: { configured?: boolean; online?: number } }

export interface RunNodeState { status: string; attempt?: number; error?: string; output?: string; startedAt?: string; finishedAt?: string }
export interface Run {
  id: string
  status: string
  workflowId: string
  input?: string
  createdAt?: string
  updatedAt?: string
  workflowSnapshot?: { name?: string; nodes?: { id: string; name?: string; type?: string }[]; edges?: { source: string; target: string; when?: string }[] }
  nodes?: Record<string, RunNodeState>
  artifacts?: { id: string; name?: string; path?: string; mediaType?: string; size?: number; nodeId?: string }[]
}

export interface Workflow {
  id: string
  name?: string
  description?: string
  status?: string
  version?: number
  projectId?: string
  generic?: boolean
  nodes?: { id: string; name?: string; type?: string; agentId?: string; scriptLanguage?: string; script?: string; rejectTo?: string }[]
  edges?: { source: string; target: string; when?: string; condition?: { values?: string[]; artifact?: string } }[]
}

export interface McpResult {
  result?: { isError?: boolean; content?: { type: string; text: string }[]; structuredContent?: { data?: unknown } }
  error?: { code?: number; message?: string }
}
