// Mirrors Go event types from internal/events/types.go

export type EventType =
  | 'loop.registered'
  | 'loop.deregistered'
  | 'loop.state_changed'
  | 'task.started'
  | 'task.completed'
  | 'task.failed'
  | 'task.retrying'
  | 'agent.spawned'
  | 'agent.progress'
  | 'agent.done'
  | 'agent.failed'
  | 'batch.started'
  | 'batch.completed'
  | 'merge.started'
  | 'merge.completed'
  | 'merge.failed'
  | 'merge.conflict_detected'
  | 'merge.conflict_resolved'
  | 'merge.conflict_unresolved'
  | 'stream.text'
  | 'stream.thinking'
  | 'stream.tool_use'
  | 'stream.tool_result'
  | 'stream.usage'
  | 'hook.started'
  | 'hook.passed'
  | 'hook.failed'
  | 'hook.skipped'
  | 'hook.fix_cycle'
  | 'human.question'
  | 'human.response'
  | 'human.guidance'
  | 'human.timeout'
  | 'human.checkin'
  | 'tokens.update'
  | 'cost.limit_reached';

export interface YaraEvent {
  id: string;
  type: EventType;
  loopId: string;
  timestamp: string;
  payload: unknown;
}

/** Safely extract a typed payload, defaulting to empty object if nullish. */
export function eventPayload<T = Record<string, unknown>>(event: { payload: unknown }): T {
  return (event.payload ?? {}) as T;
}

// ── Payload types per event ──

export interface LoopRegisteredPayload {
  projectDir: string;
  projectName: string;
  engine: string;
  mode: string;
  taskCount: number;
  taskFile?: string;
}

export interface LoopStateChangedPayload {
  newState: string;
}

export interface TaskStartedPayload {
  taskId: string;
  taskTitle: string;
  iteration?: number;
  pipeline?: string;
}

export interface TaskCompletedPayload {
  taskId?: string;
  taskTitle: string;
  inputTokens?: number;
  outputTokens?: number;
  costUSD?: number;
  sessionCostUSD?: number;
  durationMs?: number;
}

export interface TaskFailedPayload {
  taskId?: string;
  taskTitle: string;
  error?: string;
  retryable?: boolean;
  deferrals?: number;
  agentId?: string;
}

export interface StreamUsagePayload {
  inputTokens?: number;
  outputTokens?: number;
  sessionCostUSD?: number;
}

export interface ToolUsePayload {
  tool?: string;
  name?: string;
  input?: unknown;
  summary?: string;
}

export interface TokensUpdatePayload {
  tasksCompleted: number;
  tasksFailed: number;
  sessionCostUSD?: number;
}

export interface CostLimitPayload {
  action: string;
}

export interface HumanGuidancePayload {
  text: string;
  source: string;
}

export interface HumanResponsePayload {
  questionId: string;
  response?: string;
}

export interface HumanTimeoutPayload {
  questionId: string;
  question?: string;
}

export type LoopState = 'running' | 'paused' | 'stopped' | 'completed' | 'failed' | 'waiting_human';

export interface LoopSession {
  id: string;
  projectDir: string;
  projectName: string;
  engine: string;
  mode: 'sequential' | 'parallel' | 'pipeline';
  maxParallel?: number;
  state: LoopState;
  registeredAt: string;
  tasksTotal: number;
  tasksDone: number;
  tasksFailed: number;
  inputTokens: number;
  outputTokens: number;
  costUSD: number;
  activeAgents?: AgentInfo[];
  conflicts?: ConflictInfo[];
}

export interface AgentInfo {
  id: string;
  num: number;
  taskTitle: string;
  status: 'running' | 'done' | 'failed';
  step: string;
}

export interface BlockedTaskInfo {
  taskId: string;
  title: string;
  pipeline?: string;
  reason: string;
}

export interface ConflictInfo {
  conflictId: string;
  branch: string;
  targetBranch: string;
  conflictedFiles: string[];
  status: 'pending' | 'resolving' | 'resolved' | 'failed' | 'aborted';

  // Task context
  taskTitle?: string;
  taskId?: string;
  pipeline?: string;

  // AI resolution attempt
  aiAttempted?: boolean;
  aiError?: string;

  // Blocked tasks
  blockedTasks?: BlockedTaskInfo[];

  // Preserved worktree
  worktreeDir?: string;
}

export interface PendingQuestion {
  questionId: string;
  loopId: string;
  taskId?: string;
  taskTitle?: string;
  question: string;
  urgency?: string;
  askedAt: string;
}

export interface HumanQuestionPayload {
  questionId: string;
  loopId: string;
  taskId?: string;
  taskTitle?: string;
  question: string;
  options?: string[];
  urgency?: string;
  timeout?: number;
  context?: Record<string, string>;
}

export interface LoopSummary {
  id: string;
  projectDir?: string;
  projectName: string;
  engine: string;
  mode: string;
  maxParallel?: number;
  state: string;
  tasksDone: number;
  tasksTotal: number;
  inputTokens: number;
  outputTokens: number;
  costUSD: number;
  taskFile?: string;
  fileState?: 'exists' | 'deleted' | '';
  registeredAt?: string;
  disconnectedAt?: string;
  deletedAt?: string;
}

export interface DiscoveredLoop {
  projectName: string;
  projectDir: string;
  taskFile: string;
  tasksTotal: number;
  tasksDone: number;
  tasksRemaining: number;
  fileModTime: string;
  activeLoopID?: string;
  lastLoopID?: string;
  lastLoopState?: string;
  hasNewTasks?: boolean;
}

export interface WSDiscovered {
  type: 'discovered';
  discovered: DiscoveredLoop[];
}

export interface WSSnapshot {
  type: 'snapshot';
  loops: LoopSummary[];
  serverUptime: number;
}

export interface WSEvent {
  type: 'event';
  event: YaraEvent;
}

export interface WSPong {
  type: 'pong';
}

// Sent when the server's per-client send buffer overflowed and dropped
// events for this loop. The client should refetch via REST backfill.
export interface WSGap {
  type: 'events.gap';
  loopId: string;
}

export type WSServerMessage = WSSnapshot | WSEvent | WSPong | WSDiscovered | WSGap;
