export function formatTimestamp(ts: string): string {
  try {
    const d = new Date(ts);
    if (isNaN(d.getTime())) return '';
    return d.toLocaleTimeString('en-US', {
      hour12: false,
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
  } catch {
    return '';
  }
}

/** Format tool input for display — extract the key field, not raw JSON */
export function formatToolDisplay(payload: Record<string, unknown>): {
  tool: string;
  summary: string;
  detail: string;
  filePath: string;
  oldStr: string;
  newStr: string;
  content: string;
} {
  const tool = String(payload.tool ?? '');
  let input = payload.input;

  // Parse stringified JSON input
  if (typeof input === 'string') {
    try {
      input = JSON.parse(input);
    } catch {
      /* keep as string */
    }
  }

  if (!input || typeof input !== 'object') {
    return {
      tool,
      summary: String(input ?? ''),
      detail: '',
      filePath: '',
      oldStr: '',
      newStr: '',
      content: '',
    };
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
  let detail: string;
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
    detail = todos.map((t) => `${statusIcon(t.status)} ${t.content ?? t.title ?? ''}`).join('\n');
  } else {
    // Fallback: format each key cleanly
    detail = Object.entries(obj)
      .filter(([, v]) => v !== undefined && v !== null && v !== '')
      .map(([k, v]) => `${k}: ${typeof v === 'string' ? v : JSON.stringify(v)}`)
      .join('\n');
  }

  return {
    tool,
    summary,
    detail: detail !== summary ? detail : '',
    filePath,
    oldStr: old_string,
    newStr: new_string,
    content,
  };
}
