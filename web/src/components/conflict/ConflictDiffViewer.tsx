interface DiffLine {
  type: 'context' | 'added' | 'removed';
  lineNum: number;
  content: string;
}

interface ConflictDiffViewerProps {
  filePath: string;
  oursContent?: string;
  theirsContent?: string;
  conflictMarkers?: string;
}

export function parseConflictMarkers(text: string): DiffLine[] {
  if (!text) return [];
  const lines = text.split('\n');
  const result: DiffLine[] = [];
  let section: 'context' | 'ours' | 'theirs' = 'context';
  let conflictStart = -1; // index into result where current conflict block began

  lines.forEach((line, i) => {
    if (line.startsWith('<<<<<<<')) {
      section = 'ours';
      conflictStart = result.length;
      return;
    }
    if (line.startsWith('=======')) {
      section = 'theirs';
      return;
    }
    if (line.startsWith('>>>>>>>')) {
      section = 'context';
      conflictStart = -1;
      return;
    }

    if (section === 'ours') {
      result.push({ type: 'removed', lineNum: i + 1, content: line });
    } else if (section === 'theirs') {
      result.push({ type: 'added', lineNum: i + 1, content: line });
    } else {
      result.push({ type: 'context', lineNum: i + 1, content: line });
    }
  });

  // If conflict was never closed, reclassify orphaned lines as context.
  if (section !== 'context' && conflictStart >= 0) {
    for (let j = conflictStart; j < result.length; j++) {
      result[j].type = 'context';
    }
  }

  return result;
}

export function simpleDiff(ours: string, theirs: string): DiffLine[] {
  if (!ours && !theirs) return [];
  const oursLines = ours.split('\n');
  const theirsLines = theirs.split('\n');
  const result: DiffLine[] = [];

  const maxLen = Math.max(oursLines.length, theirsLines.length);
  for (let i = 0; i < maxLen; i++) {
    const o = oursLines[i];
    const t = theirsLines[i];
    if (o === t) {
      if (o !== undefined) result.push({ type: 'context', lineNum: i + 1, content: o });
    } else {
      if (o !== undefined) result.push({ type: 'removed', lineNum: i + 1, content: o });
      if (t !== undefined) result.push({ type: 'added', lineNum: i + 1, content: t });
    }
  }

  return result;
}

export function ConflictDiffViewer({ filePath, oursContent, theirsContent, conflictMarkers }: ConflictDiffViewerProps) {
  const lines = conflictMarkers
    ? parseConflictMarkers(conflictMarkers)
    : oursContent && theirsContent
      ? simpleDiff(oursContent, theirsContent)
      : [];

  return (
    <div className="bg-surface-container rounded-lg overflow-hidden border border-outline-variant/15 flex flex-col">
      {/* Header */}
      <div className="flex items-center justify-between px-4 py-3 bg-surface-container-high border-b border-outline-variant/10">
        <div className="flex gap-4">
          <div className="flex items-center gap-2">
            <div className="w-2 h-2 rounded-full bg-error" aria-hidden="true" />
            <span className="text-xs font-mono text-on-surface-variant">Removed (Current)</span>
          </div>
          <div className="flex items-center gap-2">
            <div className="w-2 h-2 rounded-full bg-success" aria-hidden="true" />
            <span className="text-xs font-mono text-on-surface-variant">Added (Incoming)</span>
          </div>
        </div>
        <span className="text-[10px] font-mono text-outline uppercase tracking-widest truncate ml-4" title={filePath}>
          {filePath}
        </span>
      </div>

      {/* Diff body */}
      <div className="overflow-x-auto">
        {lines.length === 0 ? (
          <p className="text-on-surface-variant/50 text-center py-8 text-xs uppercase tracking-widest">
            No diff data available
          </p>
        ) : (
          <table className="w-full font-mono text-sm" role="table" aria-label={`Diff for ${filePath}`}>
            <thead className="sr-only">
              <tr>
                <th scope="col">Line number</th>
                <th scope="col">Change type</th>
                <th scope="col">Content</th>
              </tr>
            </thead>
            <tbody>
              {lines.map((line, i) => {
                const bgClass =
                  line.type === 'added'
                    ? 'bg-success/[0.14] border-l-2 border-success'
                    : line.type === 'removed'
                      ? 'bg-error/[0.14] border-l-2 border-error'
                      : 'opacity-50 border-l-2 border-transparent';

                const numColor =
                  line.type === 'added'
                    ? 'text-success/60'
                    : line.type === 'removed'
                      ? 'text-error/60'
                      : 'text-outline';

                const prefix = line.type === 'added' ? '+' : line.type === 'removed' ? '-' : ' ';
                const changeLabel = line.type === 'added' ? 'Added' : line.type === 'removed' ? 'Removed' : 'Unchanged';

                return (
                  <tr key={i} className={bgClass}>
                    <td className={`w-8 text-right select-none px-2 py-0.5 ${numColor}`} aria-label={`Line ${line.lineNum}`}>
                      {line.lineNum}
                    </td>
                    <td className="sr-only">{changeLabel}</td>
                    <td className="text-on-surface px-2 py-0.5 whitespace-pre-wrap break-all">
                      {prefix}   {line.content}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}
