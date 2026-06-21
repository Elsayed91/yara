import { describe, it, expect } from 'vitest';
import { toolDisplay } from './ConversationView.utils';

describe('toolDisplay', () => {
  it('falls back to payload.name when tool missing', () => {
    const result = toolDisplay({ name: 'CustomAgent', input: { command: 'ls' } });
    expect(result.tool).toBe('CustomAgent');
  });

  it('uses payload.summary for summary when available', () => {
    const result = toolDisplay({
      tool: 'Bash',
      summary: 'Running tests',
      input: { command: 'npm test' },
    });
    // ConversationView prepends a space to summary
    expect(result.summary).toBe(' Running tests');
  });

  it('returns isBash true for Bash tool', () => {
    const result = toolDisplay({
      tool: 'Bash',
      input: { command: 'echo hello' },
    });
    expect(result.isBash).toBe(true);
  });

  it('returns editFile/editOld/editNew for Edit tool', () => {
    const result = toolDisplay({
      tool: 'Edit',
      input: { file_path: '/src/app.ts', old_string: 'foo', new_string: 'bar' },
    });
    expect(result.editFile).toBe('/src/app.ts');
    expect(result.editOld).toBe('foo');
    expect(result.editNew).toBe('bar');
  });

  it('returns writeFile/writeContent for Write tool', () => {
    const result = toolDisplay({
      tool: 'Write',
      input: { file_path: '/src/index.ts', content: 'hello' },
    });
    expect(result.writeFile).toBe('/src/index.ts');
    expect(result.writeContent).toBe('hello');
  });

  it('handles TodoWrite with status icons', () => {
    const result = toolDisplay({
      tool: 'TodoWrite',
      input: {
        todos: [
          { status: 'completed', content: 'Done task' },
          { status: 'in_progress', content: 'WIP task' },
          { status: 'pending', content: 'Next task' },
        ],
      },
    });
    expect(result.summary).toBe(' 3 items');
    expect(result.detail).toContain('✓ Done task');
    expect(result.detail).toContain('▸ WIP task');
    expect(result.detail).toContain('○ Next task');
  });

  it('handles null/missing input with summary fallback', () => {
    const result = toolDisplay({ tool: 'Read', summary: 'file.ts' });
    expect(result.summary).toBe(' file.ts');
    expect(result.detail).toBe('');
  });
});
