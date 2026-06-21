import { describe, it, expect } from 'vitest';
import { isUnifiedDiff, langFromPath } from './RichContent.utils';

describe('isUnifiedDiff', () => {
  it('returns true for valid unified diff', () => {
    const text = '@@ -1,3 +1,4 @@\n context\n-removed\n+added';
    expect(isUnifiedDiff(text)).toBe(true);
  });

  it('returns false for empty string', () => {
    expect(isUnifiedDiff('')).toBe(false);
  });

  it('returns false for plain text', () => {
    expect(isUnifiedDiff('just some regular text here')).toBe(false);
  });

  it('returns false when only hunk header present (no +/- lines)', () => {
    const text = '@@ -1,3 +1,3 @@\n context line\n another line';
    expect(isUnifiedDiff(text)).toBe(false);
  });

  it('returns false when only +/- lines (no hunk header)', () => {
    const text = '-removed line\n+added line';
    expect(isUnifiedDiff(text)).toBe(false);
  });

  it('does not false-positive on --- filename or +++ filename alone', () => {
    // "--- a/file.ts\n+++ b/file.ts" — the + in "+++ b/file.ts" is followed by +,
    // which fails [+-][^+-], so this should be false
    const text = '--- a/file.ts\n+++ b/file.ts';
    expect(isUnifiedDiff(text)).toBe(false);
  });

  it('detects diff even without file headers (just @@ and lines)', () => {
    const text = '@@ -10,5 +10,6 @@\n context\n-old line\n+new line';
    expect(isUnifiedDiff(text)).toBe(true);
  });
});

describe('langFromPath', () => {
  it('returns typescript for .ts', () => {
    expect(langFromPath('src/app.ts')).toBe('typescript');
  });

  it('returns tsx for .tsx', () => {
    expect(langFromPath('component.tsx')).toBe('tsx');
  });

  it('returns python for .py', () => {
    expect(langFromPath('script.py')).toBe('python');
  });

  it('returns bash for .sh', () => {
    expect(langFromPath('run.sh')).toBe('bash');
  });

  it('returns undefined for unknown extension', () => {
    expect(langFromPath('file.xyz')).toBeUndefined();
  });

  it('returns undefined for no extension (e.g., Makefile)', () => {
    // 'Makefile'.split('.').pop() returns 'Makefile' which is not in the map
    expect(langFromPath('Makefile')).toBeUndefined();
  });

  it('handles multiple dots correctly (.test.ts -> ts -> typescript)', () => {
    expect(langFromPath('utils.test.ts')).toBe('typescript');
  });

  it('is case insensitive (.TS -> typescript)', () => {
    expect(langFromPath('file.TS')).toBe('typescript');
  });

  it('returns yaml for both .yaml and .yml', () => {
    expect(langFromPath('config.yaml')).toBe('yaml');
    expect(langFromPath('config.yml')).toBe('yaml');
  });
});
