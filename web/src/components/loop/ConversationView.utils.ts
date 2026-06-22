/** Extract clean summary + expandable detail from tool payloads. */
export function toolDisplay(payload: Record<string, unknown>): {
  tool: string;
  summary: string;
  detail: string;
  editOld?: string;
  editNew?: string;
  editFile?: string;
  writeFile?: string;
  writeContent?: string;
  isBash?: boolean;
} {
  const tool = String(payload.tool ?? payload.name ?? 'unknown');
  let input = payload.input;
  if (typeof input === 'string') {
    try {
      input = JSON.parse(input);
    } catch {
      /* keep */
    }
  }
  if (!input || typeof input !== 'object') {
    return { tool, summary: payload.summary ? ` ${String(payload.summary)}` : '', detail: '' };
  }
  const obj = input as Record<string, unknown>;
  const filePath = String(obj.file_path ?? obj.path ?? '');
  const command = String(obj.command ?? '');
  const content = String(obj.content ?? '');
  const pattern = String(obj.pattern ?? '');
  const old_string = String(obj.old_string ?? '');
  const new_string = String(obj.new_string ?? '');

  // Summary: same one-liner the monitor tab shows via p.summary
  let summary = payload.summary ? ` ${String(payload.summary)}` : '';
  if (!summary) {
    if (command) summary = ` ${command}`;
    else if (filePath) summary = ` ${filePath}`;
    else if (pattern) summary = ` /${pattern}/`;
  }

  // Detail: expanded view with full tool input
  let detail: string;
  if (tool === 'Write' && content) {
    detail = `file: ${filePath}\n───\n${content}`;
    return { tool, summary, detail, writeFile: filePath, writeContent: content };
  } else if (tool === 'Edit' && (old_string || new_string)) {
    detail = `file: ${filePath}`;
    if (old_string) detail += `\n─ old:\n${old_string}`;
    if (new_string) detail += `\n+ new:\n${new_string}`;
    return { tool, summary, detail, editOld: old_string, editNew: new_string, editFile: filePath };
  } else if (tool === 'Bash' && command) {
    const desc = obj.description ? `# ${obj.description}\n` : '';
    detail = `${desc}$ ${command}`;
    return { tool, summary, detail, isBash: true };
  } else if (tool === 'Read' && filePath) {
    detail = filePath;
  } else if (tool === 'Grep' && pattern) {
    detail = `pattern: ${pattern}`;
    if (filePath) detail += `\npath: ${filePath}`;
  } else if (tool === 'TodoWrite' && Array.isArray(obj.todos)) {
    const todos = obj.todos as Array<Record<string, unknown>>;
    summary = ` ${todos.length} item${todos.length === 1 ? '' : 's'}`;
    const statusIcon = (s: unknown) => {
      if (s === 'completed') return '✓';
      if (s === 'in_progress') return '▸';
      return '○';
    };
    detail = todos.map((t) => `${statusIcon(t.status)} ${t.content ?? t.title ?? ''}`).join('\n');
  } else {
    detail = Object.entries(obj)
      .filter(([, v]) => v !== undefined && v !== null && v !== '')
      .map(([k, v]) => `${k}: ${typeof v === 'string' ? v : JSON.stringify(v)}`)
      .join('\n');
  }
  return { tool, summary, detail };
}
