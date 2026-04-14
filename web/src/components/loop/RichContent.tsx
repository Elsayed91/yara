import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { PrismLight as SyntaxHighlighter } from 'react-syntax-highlighter';
import type { Components } from 'react-markdown';

// Import only the languages commonly seen in coding agent output
import typescript from 'react-syntax-highlighter/dist/esm/languages/prism/typescript';
import javascript from 'react-syntax-highlighter/dist/esm/languages/prism/javascript';
import python from 'react-syntax-highlighter/dist/esm/languages/prism/python';
import bash from 'react-syntax-highlighter/dist/esm/languages/prism/bash';
import json from 'react-syntax-highlighter/dist/esm/languages/prism/json';
import yaml from 'react-syntax-highlighter/dist/esm/languages/prism/yaml';
import go from 'react-syntax-highlighter/dist/esm/languages/prism/go';
import rust from 'react-syntax-highlighter/dist/esm/languages/prism/rust';
import css from 'react-syntax-highlighter/dist/esm/languages/prism/css';
import markdown from 'react-syntax-highlighter/dist/esm/languages/prism/markdown';
import diff from 'react-syntax-highlighter/dist/esm/languages/prism/diff';
import tsx from 'react-syntax-highlighter/dist/esm/languages/prism/tsx';
import jsx from 'react-syntax-highlighter/dist/esm/languages/prism/jsx';
import sql from 'react-syntax-highlighter/dist/esm/languages/prism/sql';
import toml from 'react-syntax-highlighter/dist/esm/languages/prism/toml';

SyntaxHighlighter.registerLanguage('typescript', typescript);
SyntaxHighlighter.registerLanguage('ts', typescript);
SyntaxHighlighter.registerLanguage('javascript', javascript);
SyntaxHighlighter.registerLanguage('js', javascript);
SyntaxHighlighter.registerLanguage('python', python);
SyntaxHighlighter.registerLanguage('py', python);
SyntaxHighlighter.registerLanguage('bash', bash);
SyntaxHighlighter.registerLanguage('sh', bash);
SyntaxHighlighter.registerLanguage('shell', bash);
SyntaxHighlighter.registerLanguage('json', json);
SyntaxHighlighter.registerLanguage('yaml', yaml);
SyntaxHighlighter.registerLanguage('yml', yaml);
SyntaxHighlighter.registerLanguage('go', go);
SyntaxHighlighter.registerLanguage('rust', rust);
SyntaxHighlighter.registerLanguage('rs', rust);
SyntaxHighlighter.registerLanguage('css', css);
SyntaxHighlighter.registerLanguage('markdown', markdown);
SyntaxHighlighter.registerLanguage('md', markdown);
SyntaxHighlighter.registerLanguage('diff', diff);
SyntaxHighlighter.registerLanguage('tsx', tsx);
SyntaxHighlighter.registerLanguage('jsx', jsx);
SyntaxHighlighter.registerLanguage('sql', sql);
SyntaxHighlighter.registerLanguage('toml', toml);

// ---------------------------------------------------------------------------
// Minimal dark theme that matches the Monolith palette
// ---------------------------------------------------------------------------

export const monolithTheme: Record<string, React.CSSProperties> = {
  'pre[class*="language-"]': { background: 'transparent', margin: 0, padding: 0 },
  'code[class*="language-"]': { background: 'transparent', fontFamily: '"JetBrains Mono", monospace', fontSize: '0.75rem', lineHeight: '1.5' },
  comment: { color: 'rgba(171,171,171,0.35)' },
  prolog: { color: 'rgba(171,171,171,0.35)' },
  doctype: { color: 'rgba(171,171,171,0.35)' },
  cdata: { color: 'rgba(171,171,171,0.35)' },
  punctuation: { color: 'rgba(229,229,229,0.5)' },
  property: { color: '#aec6ff' },
  tag: { color: '#aec6ff' },
  boolean: { color: '#aec6ff' },
  number: { color: '#aec6ff' },
  constant: { color: '#aec6ff' },
  symbol: { color: '#aec6ff' },
  selector: { color: '#6a9cff' },
  'attr-name': { color: '#6a9cff' },
  string: { color: 'rgba(174,198,255,0.7)' },
  char: { color: 'rgba(174,198,255,0.7)' },
  builtin: { color: 'rgba(174,198,255,0.7)' },
  inserted: { color: '#4ade80' },
  operator: { color: 'rgba(229,229,229,0.6)' },
  entity: { color: 'rgba(229,229,229,0.6)' },
  url: { color: 'rgba(229,229,229,0.6)' },
  'attr-value': { color: 'rgba(174,198,255,0.7)' },
  keyword: { color: '#6a9cff' },
  function: { color: '#e5e5e5' },
  'class-name': { color: '#e5e5e5' },
  regex: { color: 'rgba(174,198,255,0.7)' },
  important: { color: '#6a9cff' },
  variable: { color: '#e5e5e5' },
  deleted: { color: '#ee7d77' },
};

// ---------------------------------------------------------------------------
// Inline diff renderer — detects unified diff and renders colored lines
// ---------------------------------------------------------------------------

export function isUnifiedDiff(text: string): boolean {
  // Must have at least one hunk header and some +/- lines
  return /^@@\s+-\d+/m.test(text) && /^[+-][^+-]/m.test(text);
}

function InlineDiff({ text }: { text: string }) {
  const lines = text.split('\n');
  return (
    <div className="font-mono text-xs leading-5">
      {lines.map((line, i) => {
        if (line.startsWith('@@')) {
          return (
            <div key={i} className="text-on-surface-variant/50 italic select-none">
              {line}
            </div>
          );
        }
        if (line.startsWith('+')) {
          return (
            <div key={i} className="bg-success/8 text-success/80">
              {line}
            </div>
          );
        }
        if (line.startsWith('-')) {
          return (
            <div key={i} className="bg-error/8 text-error/80">
              {line}
            </div>
          );
        }
        if (line.startsWith('diff --git') || line.startsWith('index ') || line.startsWith('---') || line.startsWith('+++')) {
          return (
            <div key={i} className="text-on-surface-variant/50">
              {line}
            </div>
          );
        }
        return (
          <div key={i} className="text-on-surface-variant/50">
            {line}
          </div>
        );
      })}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Markdown components — styled to match the Monolith monitor aesthetic
// ---------------------------------------------------------------------------

const mdComponents: Components = {
  // Code blocks and inline code
  code({ className, children, ...props }) {
    const match = /language-(\w+)/.exec(className || '');
    const codeStr = String(children).replace(/\n$/, '');

    // Fenced code block with language
    if (match) {
      // Check if code block contains a diff
      if (match[1] === 'diff' && isUnifiedDiff(codeStr)) {
        return (
          <div className="my-1.5 rounded border border-outline-variant/8 bg-surface-container-lowest/60 px-2.5 py-1.5 overflow-x-auto">
            <InlineDiff text={codeStr} />
          </div>
        );
      }
      return (
        <div className="my-1.5 rounded border border-outline-variant/8 bg-surface-container-lowest/60 overflow-x-auto">
          <SyntaxHighlighter
            style={monolithTheme}
            language={match[1]}
            PreTag="div"
            customStyle={{ background: 'transparent', padding: '0.375rem 0.625rem', margin: 0 }}
            codeTagProps={{ style: { fontFamily: '"JetBrains Mono", monospace', fontSize: '0.75rem' } }}
          >
            {codeStr}
          </SyntaxHighlighter>
        </div>
      );
    }

    // Fenced code block without language — check for diff content
    if (codeStr.includes('\n') && isUnifiedDiff(codeStr)) {
      return (
        <div className="my-1.5 rounded border border-outline-variant/8 bg-surface-container-lowest/60 px-2.5 py-1.5 overflow-x-auto">
          <InlineDiff text={codeStr} />
        </div>
      );
    }

    // Fenced code block without language
    if (codeStr.includes('\n')) {
      return (
        <div className="my-1.5 rounded border border-outline-variant/8 bg-surface-container-lowest/60 px-2.5 py-1.5 overflow-x-auto">
          <pre className="font-mono text-xs text-on-surface/70 leading-5">{codeStr}</pre>
        </div>
      );
    }

    // Inline code
    return (
      <code className="font-mono text-[0.7rem] bg-surface-container-high/60 px-1 py-0.5 rounded text-on-surface/80" {...props}>
        {children}
      </code>
    );
  },

  // Block elements — keep spacing tight to match monitor feel
  p({ children }) {
    return <p className="my-1">{children}</p>;
  },
  h1({ children }) {
    return <h1 className="text-sm font-semibold text-on-surface mt-2 mb-1">{children}</h1>;
  },
  h2({ children }) {
    return <h2 className="text-xs font-semibold text-on-surface mt-2 mb-1">{children}</h2>;
  },
  h3({ children }) {
    return <h3 className="text-xs font-semibold text-on-surface/80 mt-1.5 mb-0.5">{children}</h3>;
  },
  ul({ children }) {
    return <ul className="list-disc list-inside my-1 space-y-0.5">{children}</ul>;
  },
  ol({ children }) {
    return <ol className="list-decimal list-inside my-1 space-y-0.5">{children}</ol>;
  },
  li({ children }) {
    return <li className="text-on-surface/80">{children}</li>;
  },
  blockquote({ children }) {
    return <blockquote className="border-l-2 border-outline-variant/20 pl-2.5 my-1 text-on-surface-variant/50 italic">{children}</blockquote>;
  },
  a({ href, children }) {
    return <a href={href} className="text-primary/70 hover:text-primary underline underline-offset-2" target="_blank" rel="noopener noreferrer">{children}</a>;
  },
  strong({ children }) {
    return <strong className="font-semibold text-on-surface/90">{children}</strong>;
  },
  em({ children }) {
    return <em className="italic">{children}</em>;
  },
  hr() {
    return <hr className="border-outline-variant/10 my-2" />;
  },
  table({ children }) {
    return (
      <div className="overflow-x-auto my-1.5">
        <table className="text-xs font-mono border-collapse">{children}</table>
      </div>
    );
  },
  th({ children }) {
    return <th className="text-left px-2 py-1 border-b border-outline-variant/15 text-on-surface-variant/60 font-semibold">{children}</th>;
  },
  td({ children }) {
    return <td className="px-2 py-0.5 border-b border-outline-variant/8 text-on-surface/70">{children}</td>;
  },
};

// ---------------------------------------------------------------------------
// Exports
// ---------------------------------------------------------------------------

/** Render text as formatted markdown with syntax-highlighted code blocks. */
export function RichMarkdown({ text, className }: { text: string; className?: string }) {
  // If the raw text is a unified diff (not wrapped in markdown), render directly
  if (isUnifiedDiff(text) && !text.includes('```')) {
    return (
      <div className={className}>
        <InlineDiff text={text} />
      </div>
    );
  }

  return (
    <div className={className}>
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={mdComponents}>
        {text}
      </ReactMarkdown>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Shared HAST node renderer for syntax-highlighted diff lines
// ---------------------------------------------------------------------------

export interface SyntaxNode {
  type: string;
  value?: string | number;
  properties?: Record<string, unknown>;
  children?: SyntaxNode[];
}

type Stylesheet = Record<string, React.CSSProperties>;

export function renderSyntaxNode(node: SyntaxNode, key: number, stylesheet: Stylesheet): React.ReactNode {
  if (node.type === 'text') return node.value;
  const classNames = (node.properties?.className ?? []) as string[];
  const style = Object.assign({}, ...classNames.map(c => stylesheet[c] ?? {})) as React.CSSProperties;
  return (
    <span key={key} style={style}>
      {node.children?.map((child, i) => renderSyntaxNode(child, i, stylesheet))}
    </span>
  );
}

function HighlightedDiffBlock({ code, language, type }: { code: string; language?: string; type: 'addition' | 'deletion' }) {
  const marker = type === 'addition' ? '+' : '−';
  const markerClass = type === 'addition' ? 'text-success/50' : 'text-error/50';
  const lineClass = type === 'addition' ? 'bg-success/8' : 'bg-error/8';
  const textClass = type === 'addition' ? 'text-success/70' : 'text-error/70';

  if (!language) {
    return (
      <>
        {code.split('\n').map((line, i) => (
          <div key={i} className={`flex ${lineClass}`}>
            <span className={`w-6 shrink-0 text-center ${markerClass} select-none`}>{marker}</span>
            <span className={`flex-1 ${textClass} pr-2 whitespace-pre`}>{line}</span>
          </div>
        ))}
      </>
    );
  }

  return (
    <SyntaxHighlighter
      language={language}
      style={monolithTheme}
      wrapLines={true}
      customStyle={{ background: 'transparent', padding: 0, margin: 0 }}
      renderer={({ rows, stylesheet }) => (
        <>
          {rows.map((row: SyntaxNode, i: number) => (
            <div key={i} className={`flex ${lineClass}`}>
              <span className={`w-6 shrink-0 text-center ${markerClass} select-none`}>{marker}</span>
              <span className="flex-1 pr-2 whitespace-pre">
                {row.children?.map((child, j) => renderSyntaxNode(child, j, stylesheet))}
              </span>
            </div>
          ))}
        </>
      )}
    >
      {code}
    </SyntaxHighlighter>
  );
}

/** Render Edit tool old/new strings as a side-by-side-ish colored diff. */
export function RichEditDiff({ filePath, oldStr, newStr, className }: { filePath: string; oldStr: string; newStr: string; className?: string }) {
  const lang = langFromPath(filePath);

  return (
    <div className={`rounded border border-outline-variant/8 bg-surface-container-lowest/60 overflow-x-auto font-mono text-xs ${className ?? ''}`}>
      {/* File header */}
      <div className="px-2.5 py-1 border-b border-outline-variant/8 text-on-surface-variant/50 text-[10px]">
        {filePath}
      </div>
      <div className="px-0 py-1 leading-5">
        {oldStr && <HighlightedDiffBlock code={oldStr} language={lang} type="deletion" />}
        {newStr && <HighlightedDiffBlock code={newStr} language={lang} type="addition" />}
      </div>
    </div>
  );
}

// Map file extensions to Prism language names
const EXT_TO_LANG: Record<string, string> = {
  ts: 'typescript', tsx: 'tsx', js: 'javascript', jsx: 'jsx',
  py: 'python', go: 'go', rs: 'rust', css: 'css',
  json: 'json', yaml: 'yaml', yml: 'yaml', toml: 'toml',
  sql: 'sql', md: 'markdown', sh: 'bash', bash: 'bash',
  diff: 'diff',
};

export function langFromPath(filePath: string): string | undefined {
  const ext = filePath.split('.').pop()?.toLowerCase() ?? '';
  return EXT_TO_LANG[ext];
}

/** Render Write tool content with syntax highlighting based on file extension. */
export function RichWriteContent({ filePath, content, className }: { filePath: string; content: string; className?: string }) {
  const lang = langFromPath(filePath);
  return (
    <div className={`rounded border border-outline-variant/8 bg-surface-container-lowest/60 overflow-x-auto font-mono text-xs ${className ?? ''}`}>
      <div className="px-2.5 py-1 border-b border-outline-variant/8 text-on-surface-variant/50 text-[10px]">
        {filePath}
      </div>
      {lang ? (
        <SyntaxHighlighter
          style={monolithTheme}
          language={lang}
          PreTag="div"
          customStyle={{ background: 'transparent', padding: '0.375rem 0.625rem', margin: 0 }}
          codeTagProps={{ style: { fontFamily: '"JetBrains Mono", monospace', fontSize: '0.75rem' } }}
        >
          {content}
        </SyntaxHighlighter>
      ) : (
        <pre className="text-on-surface/70 leading-5 px-2.5 py-1.5">{content}</pre>
      )}
    </div>
  );
}

/** Render tool result/output — detects diffs, otherwise renders as markdown. */
export function RichResult({ text, className }: { text: string; className?: string }) {
  if (isUnifiedDiff(text)) {
    return (
      <div className={className}>
        <InlineDiff text={text} />
      </div>
    );
  }

  // If it looks like plain output (no markdown indicators), render as pre
  const hasMarkdown = /[*_#`\[\]|]/.test(text);
  if (!hasMarkdown) {
    return <span className={`whitespace-pre-wrap break-all ${className ?? ''}`}>{text}</span>;
  }

  return (
    <div className={className}>
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={mdComponents}>
        {text}
      </ReactMarkdown>
    </div>
  );
}
