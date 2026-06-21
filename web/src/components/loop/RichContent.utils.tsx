// ---------------------------------------------------------------------------
// Minimal dark theme that matches the Monolith palette
// ---------------------------------------------------------------------------

export const monolithTheme: Record<string, React.CSSProperties> = {
  'pre[class*="language-"]': { background: 'transparent', margin: 0, padding: 0 },
  'code[class*="language-"]': {
    background: 'transparent',
    fontFamily: '"JetBrains Mono", monospace',
    fontSize: '0.75rem',
    lineHeight: '1.5',
  },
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

export function renderSyntaxNode(
  node: SyntaxNode,
  key: number,
  stylesheet: Stylesheet,
): React.ReactNode {
  if (node.type === 'text') return node.value;
  const classNames = (node.properties?.className ?? []) as string[];
  const style = Object.assign(
    {},
    ...classNames.map((c) => stylesheet[c] ?? {}),
  ) as React.CSSProperties;
  return (
    <span key={key} style={style}>
      {node.children?.map((child, i) => renderSyntaxNode(child, i, stylesheet))}
    </span>
  );
}

// Map file extensions to Prism language names
const EXT_TO_LANG: Record<string, string> = {
  ts: 'typescript',
  tsx: 'tsx',
  js: 'javascript',
  jsx: 'jsx',
  py: 'python',
  go: 'go',
  rs: 'rust',
  css: 'css',
  json: 'json',
  yaml: 'yaml',
  yml: 'yaml',
  toml: 'toml',
  sql: 'sql',
  md: 'markdown',
  sh: 'bash',
  bash: 'bash',
  diff: 'diff',
};

export function langFromPath(filePath: string): string | undefined {
  const ext = filePath.split('.').pop()?.toLowerCase() ?? '';
  return EXT_TO_LANG[ext];
}
