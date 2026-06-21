export interface DiffLine {
  type: 'context' | 'added' | 'removed';
  lineNum: number;
  content: string;
}

export function parseConflictMarkers(text: string): DiffLine[] {
  if (!text) return [];
  const lines = text.split('\n');
  const result: DiffLine[] = [];
  let section: 'context' | 'ours' | 'theirs' = 'context';
  let conflictStart = -1; // index into result where current conflict block began

  lines.forEach((line, i) => {
    if (line.startsWith('<<<<<<<')) {
      section = 'ours';
      conflictStart = result.length;
      return;
    }
    if (line.startsWith('=======')) {
      section = 'theirs';
      return;
    }
    if (line.startsWith('>>>>>>>')) {
      section = 'context';
      conflictStart = -1;
      return;
    }

    if (section === 'ours') {
      result.push({ type: 'removed', lineNum: i + 1, content: line });
    } else if (section === 'theirs') {
      result.push({ type: 'added', lineNum: i + 1, content: line });
    } else {
      result.push({ type: 'context', lineNum: i + 1, content: line });
    }
  });

  // If conflict was never closed, reclassify orphaned lines as context.
  if (section !== 'context' && conflictStart >= 0) {
    for (let j = conflictStart; j < result.length; j++) {
      result[j].type = 'context';
    }
  }

  return result;
}

export function simpleDiff(ours: string, theirs: string): DiffLine[] {
  if (!ours && !theirs) return [];
  const oursLines = ours.split('\n');
  const theirsLines = theirs.split('\n');
  const result: DiffLine[] = [];

  const maxLen = Math.max(oursLines.length, theirsLines.length);
  for (let i = 0; i < maxLen; i++) {
    const o = oursLines[i];
    const t = theirsLines[i];
    if (o === t) {
      if (o !== undefined) result.push({ type: 'context', lineNum: i + 1, content: o });
    } else {
      if (o !== undefined) result.push({ type: 'removed', lineNum: i + 1, content: o });
      if (t !== undefined) result.push({ type: 'added', lineNum: i + 1, content: t });
    }
  }

  return result;
}
