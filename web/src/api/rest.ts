import type {
  LoopSession,
  ConflictInfo,
  YaraEvent,
  PendingQuestion,
  DiscoveredLoop,
} from '../types/events';

export interface ProjectProfile {
  project: { name?: string; language?: string; framework?: string; description?: string };
  rules: string[];
  boundaries: string[];
  notifications: { discord_webhook?: string; slack_webhook?: string; custom_webhook?: string };
  engine?: string;
  model?: string;
  hitl?: {
    enabled: boolean;
    default_timeout: number;
    checkin_interval: number;
    agent_questions: boolean;
    approval_gates?: { name: string; trigger: string; approvers?: string[] }[];
    escalation_chain?: { channel: string; delay_minutes: number }[];
  };
  hooks?: {
    pre_loop?: string[];
    pre_task?: string[];
    post_task?: string[];
    on_merge?: string[];
    post_loop?: string[];
    on_failure?: string[];
  };
  costLimits?: {
    maxCostPerTask?: number;
    maxCostPerSession?: number;
    maxTokensIn?: number;
    maxTokensOut?: number;
    onLimit?: string;
  };
  idleTimeout?: number;
}

const BASE = '/api/v1';

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const res = await fetch(`${BASE}${path}`, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || res.statusText);
  }
  return res.json();
}

export const api = {
  getLoops: (includeDeleted?: boolean) =>
    request<LoopSession[]>(includeDeleted ? '/loops?include_deleted=true' : '/loops'),
  getLoop: (id: string) => request<LoopSession>(`/loops/${id}`),
  getLoopEvents: (id: string) => request<YaraEvent[]>(`/loops/${id}/events`),
  getFileTasksForLoop: (id: string) =>
    request<{ id: string; title: string; completed: boolean }[]>(`/loops/${id}/file-tasks`),
  pauseLoop: (id: string) => request<{ ok: boolean }>(`/loops/${id}/pause`, { method: 'POST' }),
  resumeLoop: (id: string) => request<{ ok: boolean }>(`/loops/${id}/resume`, { method: 'POST' }),
  stopLoop: (id: string) => request<{ ok: boolean }>(`/loops/${id}/stop`, { method: 'POST' }),
  getConflicts: () => request<ConflictInfo[]>('/conflicts'),
  getConflict: (id: string) => request<ConflictInfo>(`/conflicts/${id}`),
  resolveConflict: (id: string, method: string) =>
    request<{ ok: boolean }>(`/conflicts/${id}/resolve`, {
      method: 'POST',
      body: JSON.stringify({ method }),
    }),
  resolveConflictAI: (id: string) =>
    request<{ ok: boolean }>(`/conflicts/${id}/resolve-ai`, { method: 'POST' }),
  abortConflict: (id: string) =>
    request<{ ok: boolean }>(`/conflicts/${id}/abort`, { method: 'POST' }),
  deleteLoop: (id: string) => request<{ ok: boolean }>(`/loops/${id}`, { method: 'DELETE' }),
  continueLoop: (id: string) =>
    request<{ ok: boolean; pid?: number }>(`/loops/${id}/continue`, { method: 'POST' }),
  terminateLoop: (id: string) =>
    request<{ ok: boolean }>(`/loops/${id}/terminate`, { method: 'POST' }),
  startLoop: (projectDir: string, taskFile: string) =>
    request<{ ok: boolean; pid?: number }>('/loops/start', {
      method: 'POST',
      body: JSON.stringify({ projectDir, taskFile }),
    }),
  getDiscovered: () => request<DiscoveredLoop[]>('/discovered'),
  getFileTasks: (projectDir: string, taskFile: string) =>
    request<{ id: string; title: string; completed: boolean }[]>(
      `/file-tasks?projectDir=${encodeURIComponent(projectDir)}&taskFile=${encodeURIComponent(taskFile)}`,
    ),
  getProjects: () => request<{ name: string; repoPath: string; trackedAt: string }[]>('/projects'),
  getServerStatus: () =>
    request<{ status: string; uptime: number; totalLoops: number; runningLoops: number }>(
      '/server/status',
    ),
  getProjectProfile: (projectDir: string) =>
    request<ProjectProfile>(`/profile?projectDir=${encodeURIComponent(projectDir)}`),

  // Human-in-the-loop (HITL) endpoints
  answerQuestion: (id: string, response: string, decision?: string) =>
    request<{ ok: boolean }>(`/questions/${id}/answer`, {
      method: 'POST',
      body: JSON.stringify({
        response,
        decision: decision ?? 'freeform',
        respondedBy: 'dashboard',
      }),
    }),
  getPendingQuestions: () => request<PendingQuestion[]>('/questions/pending'),
  getLoopQuestions: (loopId: string) => request<PendingQuestion[]>(`/loops/${loopId}/questions`),
  sendMessage: (loopId: string, text: string) =>
    request<{ ok: boolean }>(`/loops/${loopId}/message`, {
      method: 'POST',
      body: JSON.stringify({ text, source: 'dashboard' }),
    }),
};
