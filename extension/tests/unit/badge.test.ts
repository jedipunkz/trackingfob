import { describe, expect, it } from 'vitest';
import { formatBadgeText, formatCount } from '../../src/lib/badge';

describe('formatBadgeText', () => {
  it('is empty for zero, negative and missing values', () => {
    expect(formatBadgeText(0)).toBe('');
    expect(formatBadgeText(-1)).toBe('');
    expect(formatBadgeText(null)).toBe('');
    expect(formatBadgeText(undefined)).toBe('');
    expect(formatBadgeText(Number.NaN)).toBe('');
  });

  it('shows the count up to 999 and caps above', () => {
    expect(formatBadgeText(1)).toBe('1');
    expect(formatBadgeText(999)).toBe('999');
    expect(formatBadgeText(1000)).toBe('999+');
    expect(formatBadgeText(123456)).toBe('999+');
  });
});

describe('formatCount', () => {
  it('hides zero and caps large values', () => {
    expect(formatCount(0)).toBe('');
    expect(formatCount(42)).toBe('42');
    expect(formatCount(5000)).toBe('999+');
  });
});
