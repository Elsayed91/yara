import { describe, it, expect } from 'vitest';
import { formatTokens } from './format';

describe('formatTokens', () => {
  it('returns raw number string below 1000', () => {
    expect(formatTokens(0)).toBe('0');
    expect(formatTokens(1)).toBe('1');
    expect(formatTokens(999)).toBe('999');
  });

  it('returns k suffix at 1000 boundary', () => {
    expect(formatTokens(1000)).toBe('1.0k');
  });

  it('returns k with decimal for mid-range', () => {
    expect(formatTokens(1500)).toBe('1.5k');
    expect(formatTokens(999_949)).toBe('999.9k');
  });

  it('rolls over to M near boundary instead of showing 1000.0k', () => {
    expect(formatTokens(999_950)).toBe('1.0M');
    expect(formatTokens(999_999)).toBe('1.0M');
  });

  it('returns M suffix at 1_000_000 boundary', () => {
    expect(formatTokens(1_000_000)).toBe('1.0M');
  });

  it('returns M with decimal for large values', () => {
    expect(formatTokens(1_500_000)).toBe('1.5M');
    expect(formatTokens(10_000_000)).toBe('10.0M');
  });
});
