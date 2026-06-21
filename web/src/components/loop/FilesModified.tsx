import { useMemo } from 'react';
import type { YaraEvent, ToolUsePayload } from '../../types/events';
import { eventPayload } from '../../types/events';

export function extractFiles(events: YaraEvent[]): string[] {
  const files = new Set<string>();
  for (const evt of events) {
    if (evt.type === 'stream.tool_use') {
      const p = eventPayload<ToolUsePayload>(evt);
      // Extract file paths from tool calls (Read, Edit, Write).
      if (p.tool && ['Read', 'Edit', 'Write', 'read', 'edit', 'write'].includes(p.tool)) {
        const input = p.input as Record<string, unknown>;
        const path = (input?.file_path ?? input?.path ?? '') as string;
        if (path) {
          // Show only the filename, not the full path.
          const parts = path.split('/');
          files.add(parts[parts.length - 1]);
        }
      }
    }
  }
  return Array.from(files);
}

export function fileIcon(name: string): string {
  if (name.endsWith('.ts') || name.endsWith('.tsx')) return 'javascript';
  if (name.endsWith('.js') || name.endsWith('.jsx')) return 'javascript';
  if (name.endsWith('.go')) return 'code';
  if (name.endsWith('.py')) return 'code';
  if (name.endsWith('.css') || name.endsWith('.scss')) return 'palette';
  if (name.endsWith('.json') || name.endsWith('.yaml') || name.endsWith('.yml')) return 'data_object';
  if (name.endsWith('.md')) return 'description';
  return 'description';
}

export function FilesModified({ events }: { events: YaraEvent[] }) {
  const files = useMemo(() => extractFiles(events), [events]);

  if (files.length === 0) return null;

  return (
    <div className="p-5 ghost-border bg-surface-container-lowest rounded-lg">
      <h3 className="text-[0.6875rem] font-bold text-on-surface-variant uppercase tracking-widest mb-4">
        Files Modified
      </h3>
      <div className="flex flex-wrap gap-2">
        {files.map((file) => (
          <span
            key={file}
            className="px-2 py-1 bg-surface-container-high rounded border border-outline-variant/15 text-[10px] font-mono text-on-surface flex items-center gap-2"
          >
            <span className="material-symbols-outlined text-[12px] text-primary-dim" aria-hidden="true">{fileIcon(file)}</span>
            {file}
          </span>
        ))}
      </div>
    </div>
  );
}
