export interface FileDiff {
  path: string;
  status: 'modified' | 'new' | 'deleted';
  hunks: Hunk[];
  insertions: number;
  deletions: number;
}

export interface Hunk {
  header: string;
  lines: DiffLine[];
}

export interface DiffLine {
  type: 'context' | 'addition' | 'deletion' | 'hunk-header';
  content: string;
  oldLine?: number;
  newLine?: number;
}

export function parseDiff(raw: string): FileDiff[] {
  const files: FileDiff[] = [];
  // Split on "diff --git" boundaries
  const fileSections = raw.split(/^diff --git /m).filter(Boolean);

  for (const section of fileSections) {
    const lines = section.split('\n');
    // First line: "a/path b/path"
    const headerMatch = lines[0]?.match(/a\/(.+?) b\/(.+)/);
    if (!headerMatch) continue;

    const oldPath = headerMatch[1];
    const newPath = headerMatch[2];

    // Determine status
    let status: FileDiff['status'] = 'modified';
    const joinedHeader = lines.slice(0, 6).join('\n');
    if (/--- \/dev\/null/.test(joinedHeader)) {
      status = 'new';
    } else if (/\+\+\+ \/dev\/null/.test(joinedHeader)) {
      status = 'deleted';
    }

    const filePath = status === 'deleted' ? oldPath : newPath;
    const hunks: Hunk[] = [];
    let currentHunk: Hunk | null = null;
    let oldLine = 0;
    let newLine = 0;
    let insertions = 0;
    let deletions = 0;

    for (const line of lines) {
      const hunkMatch = line.match(/^@@\s+-(\d+)(?:,\d+)?\s+\+(\d+)(?:,\d+)?\s+@@(.*)/);
      if (hunkMatch) {
        currentHunk = {
          header: line,
          lines: [{ type: 'hunk-header', content: line }],
        };
        hunks.push(currentHunk);
        oldLine = parseInt(hunkMatch[1], 10);
        newLine = parseInt(hunkMatch[2], 10);
        continue;
      }

      if (!currentHunk) continue;

      if (line.startsWith('+')) {
        currentHunk.lines.push({ type: 'addition', content: line.slice(1), newLine });
        newLine++;
        insertions++;
      } else if (line.startsWith('-')) {
        currentHunk.lines.push({ type: 'deletion', content: line.slice(1), oldLine });
        oldLine++;
        deletions++;
      } else if (line.startsWith(' ') || line === '') {
        // Only add context lines if we're inside a hunk and line starts with space
        if (line.startsWith(' ')) {
          currentHunk.lines.push({ type: 'context', content: line.slice(1), oldLine, newLine });
          oldLine++;
          newLine++;
        }
      }
    }

    files.push({ path: filePath, status, hunks, insertions, deletions });
  }

  return files;
}
