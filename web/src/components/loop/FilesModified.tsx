import { useMemo } from 'react';
import type { YaraEvent } from '../../types/events';
import { extractFiles, fileIcon } from './FilesModified.utils';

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
            <span
              className="material-symbols-outlined text-[12px] text-primary-dim"
              aria-hidden="true"
            >
              {fileIcon(file)}
            </span>
            {file}
          </span>
        ))}
      </div>
    </div>
  );
}
