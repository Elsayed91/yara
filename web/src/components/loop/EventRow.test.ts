import { describe, it, expect } from 'vitest';
import { formatToolDisplay, formatTimestamp } from './EventRow.utils';

describe('formatToolDisplay', () => {
  it('extracts tool name from payload', () => {
    const result = formatToolDisplay({ tool: 'Bash', input: { command: 'ls' } });
    expect(result.tool).toBe('Bash');
  });

  it('returns empty tool string when tool missing', () => {
    const result = formatToolDisplay({ input: { command: 'ls' } });
    expect(result.tool).toBe('');
  });

  it('parses stringified JSON input', () => {
    const result = formatToolDisplay({
      tool: 'Bash',
      input: JSON.stringify({ command: 'echo hello' }),
    });
    expect(result.summary).toBe('echo hello');
  });

  it('handles non-object input as summary', () => {
    const result = formatToolDisplay({ tool: 'Bash', input: 42 });
    expect(result.summary).toBe('42');
    expect(result.detail).toBe('');
  });

  it('handles null input', () => {
    const result = formatToolDisplay({ tool: 'Bash', input: null });
    expect(result.summary).toBe('');
    expect(result.detail).toBe('');
  });

  it('formats Bash tool with command', () => {
    const result = formatToolDisplay({ tool: 'Bash', input: { command: 'npm test' } });
    expect(result.summary).toBe('npm test');
    expect(result.detail).toBe('$ npm test');
  });

  it('formats Bash tool with description', () => {
    const result = formatToolDisplay({
      tool: 'Bash',
      input: { command: 'npm test', description: 'Run tests' },
    });
    expect(result.detail).toBe('# Run tests\n$ npm test');
  });

  it('formats Write tool', () => {
    const result = formatToolDisplay({
      tool: 'Write',
      input: { file_path: '/src/index.ts', content: 'console.log("hi")' },
    });
    expect(result.summary).toBe('/src/index.ts');
    expect(result.detail).toBe('file: /src/index.ts\n───\nconsole.log("hi")');
    expect(result.filePath).toBe('/src/index.ts');
    expect(result.content).toBe('console.log("hi")');
  });

  it('formats Edit tool with old and new', () => {
    const result = formatToolDisplay({
      tool: 'Edit',
      input: { file_path: '/src/app.ts', old_string: 'foo', new_string: 'bar' },
    });
    expect(result.summary).toBe('/src/app.ts');
    expect(result.detail).toContain('file: /src/app.ts');
    expect(result.detail).toContain('─ old:\nfoo');
    expect(result.detail).toContain('+ new:\nbar');
    expect(result.oldStr).toBe('foo');
    expect(result.newStr).toBe('bar');
  });

  it('formats Edit with only new_string', () => {
    const result = formatToolDisplay({
      tool: 'Edit',
      input: { file_path: '/src/app.ts', new_string: 'bar' },
    });
    expect(result.detail).toBe('file: /src/app.ts\n+ new:\nbar');
    expect(result.detail).not.toContain('old');
  });

  it('formats Read tool', () => {
    const result = formatToolDisplay({
      tool: 'Read',
      input: { file_path: '/src/utils.ts' },
    });
    expect(result.summary).toBe('/src/utils.ts');
    // detail equals summary, so it gets cleared to ''
    expect(result.detail).toBe('');
  });

  it('formats Grep tool with pattern and path', () => {
    // Note: 'path' is consumed by filePath extraction (obj.path), so
    // we use file_path for the Grep path to keep both pattern and filePath
    const result = formatToolDisplay({
      tool: 'Grep',
      input: { pattern: 'TODO', file_path: '/src' },
    });
    // filePath is '/src', so summary picks filePath before pattern
    expect(result.summary).toBe('/src');
    expect(result.detail).toBe('pattern: TODO\npath: /src');
  });

  it('formats TodoWrite with items and status icons', () => {
    const result = formatToolDisplay({
      tool: 'TodoWrite',
      input: {
        todos: [
          { status: 'completed', content: 'Setup' },
          { status: 'in_progress', content: 'Build' },
          { status: 'pending', content: 'Deploy' },
        ],
      },
    });
    expect(result.summary).toBe('3 items');
    expect(result.detail).toBe('✓ Setup\n▸ Build\n○ Deploy');
  });

  it('TodoWrite with empty array', () => {
    const result = formatToolDisplay({
      tool: 'TodoWrite',
      input: { todos: [] },
    });
    expect(result.summary).toBe('0 items');
    expect(result.detail).toBe('');
  });

  it('falls back to key-value pairs for unknown tool', () => {
    const result = formatToolDisplay({
      tool: 'CustomTool',
      input: { foo: 'bar', count: 42 },
    });
    expect(result.detail).toContain('foo: bar');
    expect(result.detail).toContain('count: 42');
  });

  it('clears detail when it equals summary', () => {
    // Read tool: summary = filePath, detail = filePath — they are equal, so detail is cleared
    const result = formatToolDisplay({
      tool: 'Read',
      input: { file_path: '/src/index.ts' },
    });
    expect(result.summary).toBe('/src/index.ts');
    expect(result.detail).toBe('');
  });
});

describe('formatTimestamp', () => {
  it('formats valid ISO to HH:MM:SS', () => {
    const result = formatTimestamp('2024-06-15T14:30:45.000Z');
    expect(result).toMatch(/^\d{2}:\d{2}:\d{2}$/);
  });

  it('returns empty string for invalid timestamp', () => {
    expect(formatTimestamp('not-a-date')).toBe('');
    expect(formatTimestamp('')).toBe('');
  });
});
