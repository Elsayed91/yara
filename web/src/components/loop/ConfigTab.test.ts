import { describe, it, expect } from 'vitest';
import { maskWebhook, fmtNum, fmtCost, isHookActive, formatHookCommand } from './ConfigTab.utils';

describe('isHookActive', () => {
  it('false for undefined or empty array', () => {
    expect(isHookActive(undefined)).toBe(false);
    expect(isHookActive([])).toBe(false);
    expect(isHookActive('')).toBe(false);
  });

  it('true for a non-empty array of commands', () => {
    expect(isHookActive(['cargo sweep'])).toBe(true);
  });
});

describe('formatHookCommand', () => {
  it('handles the real shape — hooks are string arrays (Go []string)', () => {
    // This is the case that crashed the CONFIG tab: cmd.split on an array.
    expect(formatHookCommand(['/usr/local/bin/lint.sh'])).toBe('lint.sh');
    expect(formatHookCommand(['cmd one', 'cmd two'])).toBe('2 cmds');
  });

  it('tolerates a legacy bare string and empties', () => {
    expect(formatHookCommand('/x/y/script.sh')).toBe('script.sh');
    expect(formatHookCommand(undefined)).toBe('');
    expect(formatHookCommand([])).toBe('');
  });
});

describe('maskWebhook', () => {
  it('returns empty string for undefined', () => {
    expect(maskWebhook(undefined)).toBe('');
  });

  it('returns empty string for empty string', () => {
    expect(maskWebhook('')).toBe('');
  });

  it('returns host from valid URL', () => {
    expect(maskWebhook('https://hooks.slack.com/services/T00/B00/xxx')).toBe('hooks.slack.com');
  });

  it('returns host with port', () => {
    expect(maskWebhook('http://localhost:8080/webhook')).toBe('localhost:8080');
  });

  it('returns first 24 chars for invalid URL', () => {
    expect(maskWebhook('not-a-url-but-long-enough-to-slice')).toBe('not-a-url-but-long-enoug');
  });

  it('returns full string if shorter than 24 chars for invalid URL', () => {
    expect(maskWebhook('short')).toBe('short');
  });
});

describe('fmtNum', () => {
  it('returns raw number below 1000', () => {
    expect(fmtNum(0)).toBe('0');
    expect(fmtNum(500)).toBe('500');
    expect(fmtNum(999)).toBe('999');
  });

  it('returns k with no decimals at 1000+', () => {
    expect(fmtNum(1000)).toBe('1k');
    expect(fmtNum(5500)).toBe('6k');
  });

  it('rolls over to M near boundary instead of showing 1000k', () => {
    expect(fmtNum(999_950)).toBe('1.0M');
    expect(fmtNum(999_999)).toBe('1.0M');
  });

  it('returns M with one decimal at 1_000_000+', () => {
    expect(fmtNum(1_000_000)).toBe('1.0M');
    expect(fmtNum(2_500_000)).toBe('2.5M');
  });
});

describe('fmtCost (ConfigTab)', () => {
  it('returns $0.00 for zero', () => {
    expect(fmtCost(0)).toBe('$0.00');
  });

  it('returns $0.00 for negative', () => {
    expect(fmtCost(-1)).toBe('$0.00');
  });

  it('uses 4 decimals below 0.01', () => {
    expect(fmtCost(0.005)).toBe('$0.0050');
  });

  it('uses 2 decimals at 0.01+', () => {
    expect(fmtCost(0.01)).toBe('$0.01');
    expect(fmtCost(5.678)).toBe('$5.68');
  });
});
