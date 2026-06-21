import { describe, it, expect } from 'vitest';
import { parseDiff } from './DiffViewer.utils';

describe('parseDiff', () => {
  it('returns empty array for empty string', () => {
    expect(parseDiff('')).toEqual([]);
  });

  it('returns empty array for non-diff text', () => {
    expect(parseDiff('just some random text\nwithout diff headers')).toEqual([]);
  });

  it('detects modified file by default', () => {
    const raw = `diff --git a/src/main.ts b/src/main.ts
index abc1234..def5678 100644
--- a/src/main.ts
+++ b/src/main.ts
@@ -1,3 +1,4 @@
 import { foo } from './foo';
-const old = true;
+const updated = true;
+const extra = false;
 export default updated;`;

    const files = parseDiff(raw);
    expect(files).toHaveLength(1);
    expect(files[0].status).toBe('modified');
    expect(files[0].path).toBe('src/main.ts');
  });

  it('detects new file via --- /dev/null', () => {
    const raw = `diff --git a/src/new.ts b/src/new.ts
new file mode 100644
index 0000000..abc1234
--- /dev/null
+++ b/src/new.ts
@@ -0,0 +1,3 @@
+export const a = 1;
+export const b = 2;
+export const c = 3;`;

    const files = parseDiff(raw);
    expect(files).toHaveLength(1);
    expect(files[0].status).toBe('new');
    expect(files[0].path).toBe('src/new.ts');
  });

  it('detects deleted file via +++ /dev/null', () => {
    const raw = `diff --git a/src/old.ts b/src/old.ts
deleted file mode 100644
index abc1234..0000000
--- a/src/old.ts
+++ /dev/null
@@ -1,3 +0,0 @@
-export const a = 1;
-export const b = 2;
-export const c = 3;`;

    const files = parseDiff(raw);
    expect(files).toHaveLength(1);
    expect(files[0].status).toBe('deleted');
    expect(files[0].path).toBe('src/old.ts');
  });

  it('parses single hunk with additions, deletions, context', () => {
    const raw = `diff --git a/src/app.ts b/src/app.ts
index abc1234..def5678 100644
--- a/src/app.ts
+++ b/src/app.ts
@@ -1,4 +1,4 @@
 import { start } from './start';
-const port = 3000;
+const port = 8080;
 start(port);`;

    const files = parseDiff(raw);
    const hunk = files[0].hunks[0];
    // First line is the hunk-header itself
    expect(hunk.lines[0].type).toBe('hunk-header');
    // Context line
    expect(hunk.lines[1].type).toBe('context');
    expect(hunk.lines[1].content).toBe("import { start } from './start';");
    // Deletion
    expect(hunk.lines[2].type).toBe('deletion');
    expect(hunk.lines[2].content).toBe('const port = 3000;');
    // Addition
    expect(hunk.lines[3].type).toBe('addition');
    expect(hunk.lines[3].content).toBe('const port = 8080;');
    // Context
    expect(hunk.lines[4].type).toBe('context');
    expect(hunk.lines[4].content).toBe('start(port);');
  });

  it('tracks line numbers correctly across multiple lines', () => {
    const raw = `diff --git a/src/util.ts b/src/util.ts
index abc1234..def5678 100644
--- a/src/util.ts
+++ b/src/util.ts
@@ -1,7 +1,7 @@
 line one
 line two
 line three
-old four
-old five
+new four
+new five
 line six
 line seven`;

    const files = parseDiff(raw);
    const lines = files[0].hunks[0].lines.filter((l) => l.type !== 'hunk-header');

    // 3 context lines at start: oldLine 1,2,3 / newLine 1,2,3
    expect(lines[0]).toMatchObject({ type: 'context', oldLine: 1, newLine: 1 });
    expect(lines[1]).toMatchObject({ type: 'context', oldLine: 2, newLine: 2 });
    expect(lines[2]).toMatchObject({ type: 'context', oldLine: 3, newLine: 3 });
    // 2 deletions: oldLine 4,5
    expect(lines[3]).toMatchObject({ type: 'deletion', oldLine: 4 });
    expect(lines[4]).toMatchObject({ type: 'deletion', oldLine: 5 });
    // 2 additions: newLine 4,5
    expect(lines[5]).toMatchObject({ type: 'addition', newLine: 4 });
    expect(lines[6]).toMatchObject({ type: 'addition', newLine: 5 });
    // 2 context lines: oldLine 6,7 / newLine 6,7
    expect(lines[7]).toMatchObject({ type: 'context', oldLine: 6, newLine: 6 });
    expect(lines[8]).toMatchObject({ type: 'context', oldLine: 7, newLine: 7 });
  });

  it('parses multiple hunks in single file', () => {
    const raw = `diff --git a/src/config.ts b/src/config.ts
index abc1234..def5678 100644
--- a/src/config.ts
+++ b/src/config.ts
@@ -1,3 +1,3 @@
 const a = 1;
-const b = 2;
+const b = 22;
 const c = 3;
@@ -10,3 +10,3 @@
 const x = 10;
-const y = 20;
+const y = 200;
 const z = 30;`;

    const files = parseDiff(raw);
    expect(files).toHaveLength(1);
    expect(files[0].hunks).toHaveLength(2);
    expect(files[0].hunks[0].header).toContain('@@ -1,3 +1,3 @@');
    expect(files[0].hunks[1].header).toContain('@@ -10,3 +10,3 @@');
  });

  it('handles multi-file diff', () => {
    const raw = `diff --git a/src/a.ts b/src/a.ts
index abc1234..def5678 100644
--- a/src/a.ts
+++ b/src/a.ts
@@ -1,2 +1,3 @@
 const a = 1;
+const a2 = 2;
 export { a };
diff --git a/src/b.ts b/src/b.ts
index abc1234..def5678 100644
--- a/src/b.ts
+++ b/src/b.ts
@@ -1,3 +1,2 @@
 const b = 1;
-const b2 = 2;
 export { b };`;

    const files = parseDiff(raw);
    expect(files).toHaveLength(2);
    expect(files[0].path).toBe('src/a.ts');
    expect(files[0].insertions).toBe(1);
    expect(files[0].deletions).toBe(0);
    expect(files[1].path).toBe('src/b.ts');
    expect(files[1].insertions).toBe(0);
    expect(files[1].deletions).toBe(1);
  });

  it('skips blank empty lines (does not add as context)', () => {
    const raw = `diff --git a/src/main.ts b/src/main.ts
index abc1234..def5678 100644
--- a/src/main.ts
+++ b/src/main.ts
@@ -1,3 +1,3 @@
 line one
-line two
+line TWO
 line three`;

    // The trailing newline from template literal creates an empty "" line at the end of the hunk.
    const files = parseDiff(raw);
    const hunkLines = files[0].hunks[0].lines.filter((l) => l.type !== 'hunk-header');
    // No blank/empty lines should appear as context
    for (const l of hunkLines) {
      if (l.type === 'context') {
        expect(l.content).not.toBe('');
      }
    }
  });

  it('only adds space-prefixed lines as context', () => {
    const raw = `diff --git a/src/main.ts b/src/main.ts
index abc1234..def5678 100644
--- a/src/main.ts
+++ b/src/main.ts
@@ -1,3 +1,3 @@
 const kept = true;
-const removed = true;
+const added = true;
 const also_kept = true;`;

    const files = parseDiff(raw);
    const contextLines = files[0].hunks[0].lines.filter((l) => l.type === 'context');
    expect(contextLines).toHaveLength(2);
    expect(contextLines[0].content).toBe('const kept = true;');
    expect(contextLines[1].content).toBe('const also_kept = true;');
  });

  it('counts insertions and deletions correctly', () => {
    const raw = `diff --git a/src/calc.ts b/src/calc.ts
index abc1234..def5678 100644
--- a/src/calc.ts
+++ b/src/calc.ts
@@ -1,5 +1,6 @@
 const a = 1;
-const b = 2;
-const c = 3;
+const b = 20;
+const c = 30;
+const d = 40;
 const e = 5;`;

    const files = parseDiff(raw);
    expect(files[0].insertions).toBe(3);
    expect(files[0].deletions).toBe(2);
  });

  it('handles hunk header with function context', () => {
    const raw = `diff --git a/src/module.ts b/src/module.ts
index abc1234..def5678 100644
--- a/src/module.ts
+++ b/src/module.ts
@@ -10,5 +10,7 @@ function foo() {
 const inside = true;
-const old = false;
+const updated = false;
+const extra1 = true;
+const extra2 = true;
 return inside;`;

    const files = parseDiff(raw);
    const hunk = files[0].hunks[0];
    expect(hunk.header).toContain('function foo()');
    expect(hunk.header).toContain('@@ -10,5 +10,7 @@');

    // Line numbers should start from 10 (as specified in the hunk header)
    const contentLines = hunk.lines.filter((l) => l.type !== 'hunk-header');
    expect(contentLines[0]).toMatchObject({ type: 'context', oldLine: 10, newLine: 10 });
  });

  it('ignores lines before first hunk header', () => {
    const raw = `diff --git a/src/main.ts b/src/main.ts
index abc1234..def5678 100644
similarity index 95%
--- a/src/main.ts
+++ b/src/main.ts
@@ -1,2 +1,2 @@
-const x = 1;
+const x = 2;`;

    const files = parseDiff(raw);
    expect(files).toHaveLength(1);
    // Only one hunk, and metadata lines like "similarity index" should not appear
    expect(files[0].hunks).toHaveLength(1);
    const allContent = files[0].hunks[0].lines.map((l) => l.content);
    expect(allContent.join('\n')).not.toContain('similarity');
  });

  it('handles diff with only additions (new file)', () => {
    const raw = `diff --git a/src/brand-new.ts b/src/brand-new.ts
new file mode 100644
index 0000000..abc1234
--- /dev/null
+++ b/src/brand-new.ts
@@ -0,0 +1,4 @@
+export const one = 1;
+export const two = 2;
+export const three = 3;
+export const four = 4;`;

    const files = parseDiff(raw);
    expect(files[0].insertions).toBe(4);
    expect(files[0].deletions).toBe(0);
  });

  it('handles diff with only deletions', () => {
    const raw = `diff --git a/src/removed.ts b/src/removed.ts
deleted file mode 100644
index abc1234..0000000
--- a/src/removed.ts
+++ /dev/null
@@ -1,3 +0,0 @@
-const a = 1;
-const b = 2;
-const c = 3;`;

    const files = parseDiff(raw);
    expect(files[0].insertions).toBe(0);
    expect(files[0].deletions).toBe(3);
  });
});
