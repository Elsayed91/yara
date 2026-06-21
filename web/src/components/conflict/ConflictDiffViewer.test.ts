import { describe, it, expect } from 'vitest';
import { parseConflictMarkers, simpleDiff } from './ConflictDiffViewer';

describe('parseConflictMarkers', () => {
  it('returns empty array for empty string', () => {
    expect(parseConflictMarkers('')).toEqual([]);
  });

  it('returns empty array for falsy input', () => {
    // The function guards with `if (!text) return []`
    expect(parseConflictMarkers(undefined as unknown as string)).toEqual([]);
    expect(parseConflictMarkers(null as unknown as string)).toEqual([]);
  });

  it('parses single conflict block', () => {
    const input = [
      '<<<<<<< HEAD',
      'our line one',
      'our line two',
      '=======',
      'their line one',
      'their line two',
      '>>>>>>> feature-branch',
    ].join('\n');

    const result = parseConflictMarkers(input);
    // Marker lines are skipped, so we should have 4 content lines
    expect(result).toHaveLength(4);
    expect(result[0]).toEqual({ type: 'removed', lineNum: 2, content: 'our line one' });
    expect(result[1]).toEqual({ type: 'removed', lineNum: 3, content: 'our line two' });
    expect(result[2]).toEqual({ type: 'added', lineNum: 5, content: 'their line one' });
    expect(result[3]).toEqual({ type: 'added', lineNum: 6, content: 'their line two' });
  });

  it('treats lines before first marker as context', () => {
    const input = [
      'normal line before',
      '<<<<<<< HEAD',
      'ours',
      '=======',
      'theirs',
      '>>>>>>> branch',
    ].join('\n');

    const result = parseConflictMarkers(input);
    expect(result[0]).toEqual({ type: 'context', lineNum: 1, content: 'normal line before' });
  });

  it('treats lines after closing marker as context', () => {
    const input = [
      '<<<<<<< HEAD',
      'ours',
      '=======',
      'theirs',
      '>>>>>>> branch',
      'normal line after',
    ].join('\n');

    const result = parseConflictMarkers(input);
    const last = result[result.length - 1];
    expect(last).toEqual({ type: 'context', lineNum: 6, content: 'normal line after' });
  });

  it('handles multiple conflict sections', () => {
    const input = [
      'context before',
      '<<<<<<< HEAD',
      'ours-1',
      '=======',
      'theirs-1',
      '>>>>>>> branch',
      'middle context',
      '<<<<<<< HEAD',
      'ours-2',
      '=======',
      'theirs-2',
      '>>>>>>> branch',
      'context after',
    ].join('\n');

    const result = parseConflictMarkers(input);
    const types = result.map(r => r.type);
    expect(types).toEqual([
      'context',   // context before
      'removed',   // ours-1
      'added',     // theirs-1
      'context',   // middle context
      'removed',   // ours-2
      'added',     // theirs-2
      'context',   // context after
    ]);
  });

  it('falls back to context when closing >>>>>>> is missing', () => {
    const input = [
      '<<<<<<< HEAD',
      'ours',
      '=======',
      'theirs line 1',
      'theirs line 2',
    ].join('\n');

    const result = parseConflictMarkers(input);
    // Unclosed conflict → orphaned lines reclassified as context
    expect(result).toEqual([
      { type: 'context', lineNum: 2, content: 'ours' },
      { type: 'context', lineNum: 4, content: 'theirs line 1' },
      { type: 'context', lineNum: 5, content: 'theirs line 2' },
    ]);
  });

  it('handles markers with branch names (<<<<<<< HEAD)', () => {
    const input = [
      '<<<<<<< feature-branch-with-long-name',
      'our stuff',
      '=======',
      'their stuff',
      '>>>>>>> main',
    ].join('\n');

    const result = parseConflictMarkers(input);
    // startsWith check means any branch name suffix still triggers the marker
    expect(result).toHaveLength(2);
    expect(result[0]).toEqual({ type: 'removed', lineNum: 2, content: 'our stuff' });
    expect(result[1]).toEqual({ type: 'added', lineNum: 4, content: 'their stuff' });
  });

  it('skips marker lines from output', () => {
    const input = [
      '<<<<<<< HEAD',
      'ours',
      '=======',
      'theirs',
      '>>>>>>> branch',
    ].join('\n');

    const result = parseConflictMarkers(input);
    for (const line of result) {
      expect(line.content).not.toMatch(/^<<<<<<</);
      expect(line.content).not.toMatch(/^=======/);
      expect(line.content).not.toMatch(/^>>>>>>>/);
    }
  });

  it('lineNum reflects original position including marker lines', () => {
    const input = [
      '<<<<<<< HEAD',       // line 1 (index 0) — skipped
      'first ours line',    // line 2 (index 1)
      '=======',            // line 3 (index 2) — skipped
      'first theirs line',  // line 4 (index 3)
      '>>>>>>> branch',     // line 5 (index 4) — skipped
    ].join('\n');

    const result = parseConflictMarkers(input);
    // lineNum = i + 1, so first content after <<<<<<< at index 1 → lineNum 2
    expect(result[0].lineNum).toBe(2);
    // first theirs content at index 3 → lineNum 4
    expect(result[1].lineNum).toBe(4);
  });
});

describe('simpleDiff', () => {
  it('returns empty array for two empty strings', () => {
    const result = simpleDiff('', '');
    expect(result).toEqual([]);
  });

  it('marks all lines as context when identical', () => {
    const text = 'line one\nline two\nline three';
    const result = simpleDiff(text, text);
    expect(result).toHaveLength(3);
    for (const line of result) {
      expect(line.type).toBe('context');
    }
    expect(result[0].content).toBe('line one');
    expect(result[1].content).toBe('line two');
    expect(result[2].content).toBe('line three');
  });

  it('marks removed for ours-only content (theirs empty)', () => {
    const ours = 'line one\nline two';
    const theirs = '';
    const result = simpleDiff(ours, theirs);
    // ours: ["line one", "line two"], theirs: [""]
    // i=0: "line one" vs "" → different → removed("line one") + added("")
    // i=1: "line two" vs undefined → removed("line two")
    expect(result).toEqual([
      { type: 'removed', lineNum: 1, content: 'line one' },
      { type: 'added', lineNum: 1, content: '' },
      { type: 'removed', lineNum: 2, content: 'line two' },
    ]);
  });

  it('marks added for theirs-only content (ours empty)', () => {
    const ours = '';
    const theirs = 'line one\nline two';
    const result = simpleDiff(ours, theirs);
    // ours: [""], theirs: ["line one", "line two"]
    // i=0: "" vs "line one" → different → removed("") + added("line one")
    // i=1: undefined vs "line two" → added("line two")
    expect(result).toEqual([
      { type: 'removed', lineNum: 1, content: '' },
      { type: 'added', lineNum: 1, content: 'line one' },
      { type: 'added', lineNum: 2, content: 'line two' },
    ]);
  });

  it('handles lines that differ at same position', () => {
    const ours = 'const a = 1;\nconst b = 2;';
    const theirs = 'const a = 10;\nconst b = 20;';
    const result = simpleDiff(ours, theirs);
    expect(result).toEqual([
      { type: 'removed', lineNum: 1, content: 'const a = 1;' },
      { type: 'added', lineNum: 1, content: 'const a = 10;' },
      { type: 'removed', lineNum: 2, content: 'const b = 2;' },
      { type: 'added', lineNum: 2, content: 'const b = 20;' },
    ]);
  });

  it('handles asymmetric lengths (ours longer)', () => {
    const ours = 'same\nextra ours 1\nextra ours 2';
    const theirs = 'same';
    const result = simpleDiff(ours, theirs);
    // i=0: "same" === "same" → context
    // i=1: "extra ours 1" vs undefined → removed
    // i=2: "extra ours 2" vs undefined → removed
    expect(result).toEqual([
      { type: 'context', lineNum: 1, content: 'same' },
      { type: 'removed', lineNum: 2, content: 'extra ours 1' },
      { type: 'removed', lineNum: 3, content: 'extra ours 2' },
    ]);
  });

  it('handles asymmetric lengths (theirs longer)', () => {
    const ours = 'same';
    const theirs = 'same\nextra theirs 1\nextra theirs 2';
    const result = simpleDiff(ours, theirs);
    // i=0: "same" === "same" → context
    // i=1: undefined vs "extra theirs 1" → added
    // i=2: undefined vs "extra theirs 2" → added
    expect(result).toEqual([
      { type: 'context', lineNum: 1, content: 'same' },
      { type: 'added', lineNum: 2, content: 'extra theirs 1' },
      { type: 'added', lineNum: 3, content: 'extra theirs 2' },
    ]);
  });
});
