import { describe, it, expect } from 'vitest';
import { extractFiles, fileIcon } from './FilesModified.utils';
import { makeEvent } from '../../test/helpers';

describe('extractFiles', () => {
  it('returns empty array for no events', () => {
    expect(extractFiles([])).toEqual([]);
  });

  it('extracts filenames from Read tool events', () => {
    const events = [
      makeEvent('stream.tool_use', {
        tool: 'Read',
        input: { file_path: '/home/user/src/main.ts' },
      }),
    ];
    expect(extractFiles(events)).toEqual(['main.ts']);
  });

  it('extracts from Write using input.path', () => {
    const events = [
      makeEvent('stream.tool_use', { tool: 'Write', input: { path: '/a/b/file.go' } }),
    ];
    expect(extractFiles(events)).toEqual(['file.go']);
  });

  it('extracts from Edit tool', () => {
    const events = [
      makeEvent('stream.tool_use', {
        tool: 'Edit',
        input: { file_path: '/src/components/App.tsx' },
      }),
    ];
    expect(extractFiles(events)).toEqual(['App.tsx']);
  });

  it('deduplicates same filename', () => {
    const events = [
      makeEvent('stream.tool_use', { tool: 'Read', input: { file_path: '/src/app.ts' } }),
      makeEvent('stream.tool_use', { tool: 'Edit', input: { file_path: '/src/app.ts' } }),
    ];
    expect(extractFiles(events)).toEqual(['app.ts']);
  });

  it('handles case-insensitive tool names (read, edit, write)', () => {
    const events = [
      makeEvent('stream.tool_use', { tool: 'read', input: { file_path: '/src/a.ts' } }),
      makeEvent('stream.tool_use', { tool: 'edit', input: { file_path: '/src/b.ts' } }),
      makeEvent('stream.tool_use', { tool: 'write', input: { file_path: '/src/c.ts' } }),
    ];
    expect(extractFiles(events)).toEqual(['a.ts', 'b.ts', 'c.ts']);
  });

  it('skips non-Read/Edit/Write tools (Bash, Grep)', () => {
    const events = [
      makeEvent('stream.tool_use', { tool: 'Bash', input: { command: 'ls' } }),
      makeEvent('stream.tool_use', { tool: 'Grep', input: { pattern: 'foo', path: '/src' } }),
    ];
    expect(extractFiles(events)).toEqual([]);
  });

  it('skips events that are not stream.tool_use', () => {
    const events = [
      makeEvent('stream.text', { text: 'hello' }),
      makeEvent('task.started', { taskTitle: 'Build' }),
    ];
    expect(extractFiles(events)).toEqual([]);
  });

  it('skips events with empty path', () => {
    const events = [
      makeEvent('stream.tool_use', { tool: 'Read', input: { file_path: '' } }),
      makeEvent('stream.tool_use', { tool: 'Write', input: {} }),
    ];
    expect(extractFiles(events)).toEqual([]);
  });
});

describe('fileIcon', () => {
  it('returns javascript for .ts', () => {
    expect(fileIcon('app.ts')).toBe('javascript');
  });

  it('returns javascript for .jsx', () => {
    expect(fileIcon('component.jsx')).toBe('javascript');
  });

  it('returns code for .go', () => {
    expect(fileIcon('main.go')).toBe('code');
  });

  it('returns code for .py', () => {
    expect(fileIcon('script.py')).toBe('code');
  });

  it('returns palette for .css', () => {
    expect(fileIcon('styles.css')).toBe('palette');
  });

  it('returns palette for .scss', () => {
    expect(fileIcon('theme.scss')).toBe('palette');
  });

  it('returns data_object for .json', () => {
    expect(fileIcon('package.json')).toBe('data_object');
  });

  it('returns data_object for .yaml', () => {
    expect(fileIcon('config.yaml')).toBe('data_object');
  });

  it('returns description for .md', () => {
    expect(fileIcon('README.md')).toBe('description');
  });

  it('returns description as default for unknown extension', () => {
    expect(fileIcon('file.xyz')).toBe('description');
  });
});
