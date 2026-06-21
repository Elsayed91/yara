/* ── Helpers ───────────────────────────────────────────────────── */

export function maskWebhook(url?: string): string {
  if (!url) return '';
  try {
    return new URL(url).host;
  } catch {
    return url.slice(0, 24);
  }
}

export function fmtNum(v: number): string {
  if (v >= 999_950) return `${(v / 1_000_000).toFixed(1)}M`;
  if (v >= 1000) return `${(v / 1000).toFixed(0)}k`;
  return String(v);
}

export function fmtCost(v: number): string {
  if (v <= 0) return '$0.00';
  if (v < 0.01) return `$${v.toFixed(4)}`;
  return `$${v.toFixed(2)}`;
}

// Hook values are string arrays in the profile (Go []string). Older configs
// may carry a bare string, so tolerate both rather than assume.
export type HookValue = string | string[] | undefined;

export function isHookActive(cmd: HookValue): boolean {
  return Array.isArray(cmd) ? cmd.length > 0 : !!cmd;
}

export function formatHookCommand(cmd: HookValue): string {
  const cmds = Array.isArray(cmd) ? cmd : cmd ? [cmd] : [];
  if (cmds.length === 0) return '';
  if (cmds.length > 1) return `${cmds.length} cmds`;
  return cmds[0].split('/').pop()?.slice(0, 16) ?? 'script';
}
