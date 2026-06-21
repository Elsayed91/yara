import { useState } from 'react';
import type { YaraEvent } from '../../types/events';
import { RichEditDiff, RichWriteContent } from './RichContent';

export function formatTimestamp(ts: string): string {
  try {
    const d = new Date(ts);
    if (isNaN(d.getTime())) return '';
    return d.toLocaleTimeString('en-US', { hour12: false, hour: '2-digit', minute: '2-digit', second: '2-digit' });
  } catch {
    return '';
  }
}

/** Format tool input for display — extract the key field, not raw JSON */
export function formatToolDisplay(payload: Record<string, unknown>): { tool: string; summary: string; detail: string; filePath: string; oldStr: string; newStr: string; content: string } {
  const tool = String(payload.tool ?? '');
  let input = payload.input;

  // Parse stringified JSON input
  if (typeof input === 'string') {
    try { input = JSON.parse(input); } catch { /* keep as string */ }
  }

  if (!input || typeof input !== 'object') {
    return { tool, summary: String(input ?? ''), detail: '', filePath: '', oldStr: '', newStr: '', content: '' };
  }

  const obj = input as Record<string, unknown>;
  const filePath = String(obj.file_path ?? obj.path ?? '');
  const command = String(obj.command ?? '');
  const content = String(obj.content ?? '');
  const pattern = String(obj.pattern ?? '');
  const old_string = String(obj.old_string ?? '');
  const new_string = String(obj.new_string ?? '');

  // Build a clean summary (what you see collapsed)
  let summary = '';
  if (command) summary = command;
  else if (filePath) summary = filePath;
  else if (pattern) summary = `/${pattern}/`;

  // Build a clean detail (what you see expanded) — not raw JSON
  let detail = '';
  if (tool === 'Write' && content) {
    detail = `file: ${filePath}\n───\n${content}`;
  } else if (tool === 'Edit' && (old_string || new_string)) {
    detail = `file: ${filePath}`;
    if (old_string) detail += `\n─ old:\n${old_string}`;
    if (new_string) detail += `\n+ new:\n${new_string}`;
  } else if (tool === 'Bash' && command) {
    const desc = obj.description ? `# ${obj.description}\n` : '';
    detail = `${desc}$ ${command}`;
  } else if (tool === 'Read' && filePath) {
    detail = filePath;
  } else if (tool === 'Grep' && pattern) {
    detail = `pattern: ${pattern}`;
    if (filePath) detail += `\npath: ${filePath}`;
  } else if (tool === 'TodoWrite' && Array.isArray(obj.todos)) {
    const todos = obj.todos as Array<Record<string, unknown>>;
    summary = `${todos.length} item${todos.length === 1 ? '' : 's'}`;
    const statusIcon = (s: unknown) => {
      if (s === 'completed') return '✓';
      if (s === 'in_progress') return '▸';
      return '○';
    };
    detail = todos
      .map((t) => `${statusIcon(t.status)} ${t.content ?? t.title ?? ''}`)
      .join('\n');
  } else {
    // Fallback: format each key cleanly
    detail = Object.entries(obj)
      .filter(([, v]) => v !== undefined && v !== null && v !== '')
      .map(([k, v]) => `${k}: ${typeof v === 'string' ? v : JSON.stringify(v)}`)
      .join('\n');
  }

  return { tool, summary, detail: detail !== summary ? detail : '', filePath, oldStr: old_string, newStr: new_string, content };
}

const ExpandBtn = ({ expanded, onClick, className }: { expanded: boolean; onClick: () => void; className?: string }) => (
  <button
    onClick={onClick}
    className={`shrink-0 w-11 h-11 flex items-center justify-center rounded text-[10px] font-mono text-on-surface-variant hover:text-primary hover:bg-surface-container-high transition-colors ${className ?? ''}`}
    aria-label={expanded ? 'Collapse event details' : 'Expand event details'}
  >
    {expanded ? '−' : '+'}
  </button>
);

export function EventRow({ event, globalExpanded }: { event: YaraEvent; globalExpanded: boolean }) {
  const [localExpanded, setLocalExpanded] = useState<boolean | null>(null);
  const expanded = localExpanded ?? globalExpanded;
  const p = (event.payload ?? {}) as Record<string, unknown>;

  // --- Thinking block ---
  if (event.type === 'stream.thinking') {
    const text = String(p.text ?? '');
    if (!text) return null;
    return (
      <div className="py-2">
        <div className="p-4 border-l-2 bg-surface-container-high/40 rounded-r-lg relative" style={{ borderImage: 'linear-gradient(180deg, var(--color-primary), var(--color-tertiary)) 1' }}>
          <div className="flex items-center gap-2 mb-1">
            <span className="material-symbols-outlined text-primary text-sm" aria-hidden="true">psychology</span>
            <span className="text-[0.6875rem] font-bold text-primary uppercase tracking-widest">
              Agent Thought Process
            </span>
            {text.length > 200 && (
              <ExpandBtn expanded={expanded} onClick={() => setLocalExpanded(!expanded)} className="absolute top-3 right-3" />
            )}
          </div>
          <p className={`text-on-surface italic opacity-90 ${expanded ? 'whitespace-pre-wrap' : 'line-clamp-3'}`}>
            {text}
          </p>
        </div>
      </div>
    );
  }

  // --- Tool use (color-coded by tool type) ---
  if (event.type === 'stream.tool_use') {
    const { tool, summary, detail, filePath, oldStr, newStr, content } = formatToolDisplay(p);
    const hasMore = detail.length > 0;

    // Color coding: read=blue, write/edit=green, search=purple, exec=amber
    const toolColors: Record<string, { icon: string; text: string }> = {
      Read:  { icon: 'text-primary', text: 'text-primary' },
      Edit:  { icon: 'text-success', text: 'text-success' },
      Write: { icon: 'text-success', text: 'text-success' },
      Grep:  { icon: 'text-search', text: 'text-search' },
      Glob:  { icon: 'text-search', text: 'text-search' },
      Bash:  { icon: 'text-exec', text: 'text-exec' },
    };
    const colors = toolColors[tool] ?? { icon: 'text-tertiary', text: 'text-tertiary' };

    return (
      <div className="py-1.5 flex items-start gap-2 relative group">
        <span className={`material-symbols-outlined ${colors.icon} text-sm shrink-0 mt-0.5`} aria-hidden="true">bolt</span>
        <div className="min-w-0 flex-1 pr-8">
          <span className={`${colors.text} font-bold`}>{tool}</span>{' '}
          {expanded && hasMore ? (
            tool === 'Edit' && filePath && (oldStr || newStr) ? (
              <RichEditDiff filePath={filePath} oldStr={oldStr} newStr={newStr} className="mt-1" />
            ) : tool === 'Write' && filePath && content ? (
              <RichWriteContent filePath={filePath} content={content} className="mt-1" />
            ) : (
              <pre className="text-on-surface whitespace-pre-wrap break-all mt-1 text-xs bg-surface-container-lowest/50 p-2 rounded border border-outline-variant/10">
                {detail}
              </pre>
            )
          ) : (
            <span className="text-on-surface">{summary}</span>
          )}
        </div>
        {hasMore && (
          <ExpandBtn expanded={expanded} onClick={() => setLocalExpanded(!expanded)} className="absolute top-1.5 right-0" />
        )}
      </div>
    );
  }

  // --- Tool result: skip if it duplicates the previous stream.text ---
  if (event.type === 'stream.tool_result') {
    // Tool results often duplicate the final stream.text. Skip them to avoid noise.
    return null;
  }

  // --- Text output ---
  if (event.type === 'stream.text') {
    const text = String(p.text ?? '');
    if (!text) return null;
    const hasMore = text.length > 150;
    return (
      <div className="py-1 flex items-start gap-2 relative">
        <span className="material-symbols-outlined text-on-surface text-sm shrink-0 mt-0.5" aria-hidden="true">play_arrow</span>
        <div className={`text-on-surface flex-1 pr-8 ${expanded ? 'whitespace-pre-wrap' : 'line-clamp-2'}`}>
          {text}
        </div>
        {hasMore && (
          <ExpandBtn expanded={expanded} onClick={() => setLocalExpanded(!expanded)} className="absolute top-1 right-0" />
        )}
      </div>
    );
  }

  // --- Usage: hidden (metrics panel tracks totals) ---
  if (event.type === 'stream.usage') {
    return null;
  }

  // --- Task started ---
  if (event.type === 'task.started') {
    return (
      <div className="py-2 flex items-center gap-3">
        <span className="shrink-0 w-16 text-on-surface-variant/50 text-xs">{formatTimestamp(event.timestamp)}</span>
        <span className="text-primary-dim font-bold text-xs">[STARTED]</span>
        <span className="text-on-surface text-sm">{String(p.taskTitle ?? '')}</span>
      </div>
    );
  }

  // --- Task completed ---
  if (event.type === 'task.completed') {
    return (
      <div className="py-2 flex items-center gap-3">
        <span className="shrink-0 w-16 text-on-surface-variant/50 text-xs">{formatTimestamp(event.timestamp)}</span>
        <span className="text-success font-bold text-xs">[COMPLETED]</span>
        <span className="text-on-surface text-sm">
          {String(p.taskTitle ?? '')} — {String(p.inputTokens ?? 0)}/{String(p.outputTokens ?? 0)} tokens
        </span>
      </div>
    );
  }

  // --- Task failed ---
  if (event.type === 'task.failed') {
    return (
      <div className="py-2 flex items-center gap-3">
        <span className="shrink-0 w-16 text-on-surface-variant/50 text-xs">{formatTimestamp(event.timestamp)}</span>
        <span className="text-error font-bold text-xs">[FAILED]</span>
        <span className="text-error-dim text-sm">{String(p.error ?? '')}</span>
      </div>
    );
  }

  // --- Agent spawned ---
  if (event.type === 'agent.spawned') {
    return (
      <div className="py-1.5 flex items-center gap-3">
        <span className="shrink-0 w-16 text-on-surface-variant/50 text-xs">{formatTimestamp(event.timestamp)}</span>
        <span className="text-tertiary-fixed font-bold text-xs">[SPAWNED]</span>
        <span className="text-on-surface text-sm">Agent #{String(p.agentNum ?? '')} — {String(p.taskTitle ?? '')}</span>
      </div>
    );
  }

  // --- Agent done ---
  if (event.type === 'agent.done') {
    return (
      <div className="py-1.5 flex items-center gap-3">
        <span className="shrink-0 w-16 text-on-surface-variant/50 text-xs">{formatTimestamp(event.timestamp)}</span>
        <span className="text-success font-bold text-xs">[DONE]</span>
        <span className="text-on-surface text-sm">Agent #{String(p.agentNum ?? p.agentId ?? '')}</span>
      </div>
    );
  }

  // --- Agent failed ---
  if (event.type === 'agent.failed') {
    return (
      <div className="py-1.5 flex items-center gap-3">
        <span className="shrink-0 w-16 text-on-surface-variant/50 text-xs">{formatTimestamp(event.timestamp)}</span>
        <span className="text-error font-bold text-xs">[FAILED]</span>
        <span className="text-error-dim text-sm">Agent #{String(p.agentNum ?? '')}: {String(p.error ?? '')}</span>
      </div>
    );
  }

  // --- Human Question ---
  if (event.type === 'human.question') {
    return (
      <div className="py-2 flex items-start gap-3">
        <span className="shrink-0 w-16 text-on-surface-variant/50 text-xs">{formatTimestamp(event.timestamp)}</span>
        <span className="text-amber-400 font-bold text-xs">[QUESTION]</span>
        <span className="text-on-surface text-sm">{String(p.question ?? '')}</span>
      </div>
    );
  }

  // --- Human Response ---
  if (event.type === 'human.response') {
    return (
      <div className="py-2 flex items-start gap-3">
        <span className="shrink-0 w-16 text-on-surface-variant/50 text-xs">{formatTimestamp(event.timestamp)}</span>
        <span className="text-green-400 font-bold text-xs">[ANSWER]</span>
        <span className="text-on-surface text-sm">{String(p.response ?? '')}</span>
      </div>
    );
  }

  // --- Human Timeout ---
  if (event.type === 'human.timeout') {
    return (
      <div className="py-2 flex items-start gap-3">
        <span className="shrink-0 w-16 text-on-surface-variant/50 text-xs">{formatTimestamp(event.timestamp)}</span>
        <span className="text-orange-400 font-bold text-xs">[TIMEOUT]</span>
        <span className="text-on-surface-variant text-sm">No response received for: {String(p.question ?? '')}</span>
      </div>
    );
  }

  // --- Default ---
  return (
    <div className="py-1.5 flex items-center gap-3">
      <span className="shrink-0 w-16 text-on-surface-variant/50 text-xs">{formatTimestamp(event.timestamp)}</span>
      <span className="text-on-surface-variant font-bold text-xs">[{event.type.split('.').pop()?.toUpperCase()}]</span>
      <span className="text-on-surface-variant text-sm">{event.type}</span>
    </div>
  );
}
