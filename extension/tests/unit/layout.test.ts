import { describe, expect, it } from 'vitest';
import { computeLayout, LAYOUT_BREAKPOINT } from '../../src/lib/layout';

describe('computeLayout', () => {
  it('uses an overlay menu below 480px regardless of the collapsed flag', () => {
    for (const collapsed of [false, true]) {
      expect(computeLayout(320, collapsed)).toEqual({ mode: 'overlay', menuWidth: 0, compactMenu: false, showMenuButton: true });
      expect(computeLayout(LAYOUT_BREAKPOINT - 1, collapsed).mode).toBe('overlay');
    }
  });

  it('docks the menu at 480px and above', () => {
    expect(computeLayout(LAYOUT_BREAKPOINT, false)).toEqual({ mode: 'docked', menuWidth: 200, compactMenu: false, showMenuButton: false });
    expect(computeLayout(800, false).menuWidth).toBe(200);
  });

  it('collapses the docked menu to 56px icons and counts', () => {
    expect(computeLayout(600, true)).toEqual({ mode: 'docked', menuWidth: 56, compactMenu: true, showMenuButton: false });
  });
});
