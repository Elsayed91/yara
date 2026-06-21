import { describe, it, expect } from 'vitest';
import { fmtDur, fmtCost, fmtTokens } from './MetricsTab.utils';

describe('fmtDur', () => {
  it('returns dash for zero', () => {
    expect(fmtDur(0)).toBe('—');
  });

  it('returns dash for negative', () => {
    expect(fmtDur(-100)).toBe('—');
  });

  it('returns 0s for sub-second (rounds down)', () => {
    expect(fmtDur(500)).toBe('0s');
    expect(fmtDur(999)).toBe('0s');
  });

  it('formats seconds', () => {
    expect(fmtDur(30_000)).toBe('30s');
  });

  it('formats minutes and seconds', () => {
    expect(fmtDur(90_000)).toBe('1m 30s');
  });

  it('formats hours and minutes', () => {
    expect(fmtDur(3_900_000)).toBe('1h 5m');
  });

  it('drops seconds when hours present', () => {
    expect(fmtDur(3_661_000)).toBe('1h 1m');
  });
});

describe('fmtCost', () => {
  it('returns $0.00 for zero', () => {
    expect(fmtCost(0)).toBe('$0.00');
  });

  it('returns $0.00 for negative', () => {
    expect(fmtCost(-5)).toBe('$0.00');
  });

  it('uses 4 decimals below 0.01', () => {
    expect(fmtCost(0.005)).toBe('$0.0050');
    expect(fmtCost(0.0099)).toBe('$0.0099');
  });

  it('uses 2 decimals at 0.01 and above', () => {
    expect(fmtCost(0.01)).toBe('$0.01');
    expect(fmtCost(1.234)).toBe('$1.23');
    expect(fmtCost(99.999)).toBe('$100.00');
  });
});

describe('fmtTokens', () => {
  it('returns 0 for zero and negative', () => {
    expect(fmtTokens(0)).toBe('0');
    expect(fmtTokens(-10)).toBe('0');
  });

  it('returns raw number below 1000', () => {
    expect(fmtTokens(999)).toBe('999');
  });

  it('returns k suffix at 1000', () => {
    expect(fmtTokens(1000)).toBe('1.0k');
    expect(fmtTokens(5500)).toBe('5.5k');
  });

  it('returns M suffix at 1_000_000', () => {
    expect(fmtTokens(1_000_000)).toBe('1.0M');
    expect(fmtTokens(2_500_000)).toBe('2.5M');
  });
});
