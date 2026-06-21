import { useState, useMemo } from 'react';
import { PrismLight as SyntaxHighlighter } from 'react-syntax-highlighter';
import { monolithTheme, langFromPath, renderSyntaxNode } from './RichContent.utils';
import { parseDiff } from './DiffViewer.utils';
import type { FileDiff, Hunk, DiffLine } from './DiffViewer.utils';

interface DiffViewerProps {
  diff: string;
}

function FileHeader({
  file,
  expanded,
  onToggle,
}: {
  file: FileDiff;
  expanded: boolean;
  onToggle: () => void;
}) {
  return (
    <button
      onClick={onToggle}
      aria-expanded={expanded}
      className="w-full flex items-center gap-2 px-3 py-2 bg-surface-container border-b border-outline-variant/10 hover:bg-surface-container-high/60 transition-colors text-left sticky top-0 z-10"
    >
      <span
        className={`material-symbols-outlined text-xs text-on-surface-variant transition-transform duration-200 ${expanded ? 'rotate-90' : ''}`}
        aria-hidden="true"
      >
        chevron_right
      </span>
      <span className="font-mono text-xs text-on-surface truncate flex-1">{file.path}</span>
      {file.status === 'new' && (
        <span className="text-[10px] font-mono font-semibold text-success bg-success/10 px-1.5 py-0.5 rounded">
          NEW
        </span>
      )}
      {file.status === 'deleted' && (
        <span className="text-[10px] font-mono font-semibold text-error bg-error/10 px-1.5 py-0.5 rounded">
          DELETED
        </span>
      )}
      {file.status === 'modified' && (
        <span className="text-[10px] font-mono tabular-nums shrink-0">
          <span className="text-success">+{file.insertions}</span>
          <span className="text-error ml-1">-{file.deletions}</span>
        </span>
      )}
    </button>
  );
}

import type { SyntaxNode } from './RichContent.utils';

function DiffLines({ hunk, language }: { hunk: Hunk; language?: string }) {
  const hunkHeader = hunk.lines.find((l) => l.type === 'hunk-header');
  const codeLines = hunk.lines.filter((l) => l.type !== 'hunk-header');

  const renderLine = (line: DiffLine, content: React.ReactNode, key: number) => {
    const bgClass =
      line.type === 'addition' ? 'bg-success/10' : line.type === 'deletion' ? 'bg-error/10' : '';

    const markerClass =
      line.type === 'addition'
        ? 'text-success'
        : line.type === 'deletion'
          ? 'text-error'
          : 'text-transparent';

    const marker = line.type === 'addition' ? '+' : line.type === 'deletion' ? '-' : ' ';

    return (
      <div key={key} className={`flex font-mono text-xs leading-5 ${bgClass}`}>
        <span className="w-10 shrink-0 text-right pr-1 text-on-surface-variant/50 select-none">
          {line.type !== 'addition' ? line.oldLine : ''}
        </span>
        <span className="w-10 shrink-0 text-right pr-2 text-on-surface-variant/50 select-none">
          {line.type !== 'deletion' ? line.newLine : ''}
        </span>
        <span className={`w-4 shrink-0 text-center select-none ${markerClass}`}>{marker}</span>
        <span className="flex-1 whitespace-pre pr-3 text-on-surface/80">{content}</span>
      </div>
    );
  };

  return (
    <>
      {hunkHeader && (
        <div className="px-3 py-1 text-on-surface-variant/50 italic text-xs font-mono select-none bg-surface-container-lowest/50">
          {hunkHeader.content}
        </div>
      )}
      {language && codeLines.length > 0 ? (
        <SyntaxHighlighter
          language={language}
          style={monolithTheme}
          wrapLines={true}
          customStyle={{ background: 'transparent', padding: 0, margin: 0 }}
          renderer={({ rows, stylesheet }) => (
            <>
              {rows.map((row: SyntaxNode, i: number) => {
                const line = codeLines[i];
                if (!line) return null;
                return renderLine(
                  line,
                  row.children?.map((child, j) => renderSyntaxNode(child, j, stylesheet)),
                  i,
                );
              })}
            </>
          )}
        >
          {codeLines.map((l) => l.content).join('\n')}
        </SyntaxHighlighter>
      ) : (
        codeLines.map((line, i) => renderLine(line, line.content, i))
      )}
    </>
  );
}

export function DiffViewer({ diff }: DiffViewerProps) {
  const files = useMemo(() => parseDiff(diff), [diff]);
  const [expandedFiles, setExpandedFiles] = useState<Set<number>>(new Set());

  const totals = useMemo(() => {
    let ins = 0;
    let del = 0;
    for (const f of files) {
      ins += f.insertions;
      del += f.deletions;
    }
    return { filesChanged: files.length, insertions: ins, deletions: del };
  }, [files]);

  const toggleFile = (index: number) => {
    setExpandedFiles((prev) => {
      const next = new Set(prev);
      if (next.has(index)) {
        next.delete(index);
      } else {
        next.add(index);
      }
      return next;
    });
  };

  if (files.length === 0) {
    return (
      <div className="text-on-surface-variant/50 text-xs text-center py-3 font-mono">
        No diff data available
      </div>
    );
  }

  return (
    <div className="mt-2 rounded-lg overflow-hidden border border-outline-variant/10">
      {/* Summary line */}
      <div className="px-3 py-2 text-[10px] font-mono text-on-surface-variant bg-surface-container-lowest border-b border-outline-variant/10">
        {totals.filesChanged} file{totals.filesChanged !== 1 ? 's' : ''} changed,{' '}
        <span className="text-success">
          {totals.insertions} insertion{totals.insertions !== 1 ? 's' : ''}
        </span>
        ,{' '}
        <span className="text-error">
          {totals.deletions} deletion{totals.deletions !== 1 ? 's' : ''}
        </span>
      </div>

      {/* File diffs */}
      <div className="max-h-[500px] overflow-y-auto">
        {files.map((file, index) => {
          const isExpanded = expandedFiles.has(index);
          return (
            <div key={index}>
              <FileHeader file={file} expanded={isExpanded} onToggle={() => toggleFile(index)} />
              {isExpanded && (
                <div className="bg-surface-container-lowest">
                  {file.hunks.map((hunk, hi) => (
                    <DiffLines key={hi} hunk={hunk} language={langFromPath(file.path)} />
                  ))}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}
