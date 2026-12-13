// Side panel layout by width (design 6.2).

export const LAYOUT_BREAKPOINT = 480;
export const MENU_WIDTH_EXPANDED = 200;
export const MENU_WIDTH_COLLAPSED = 56;

export type LayoutMode = 'overlay' | 'docked';

export interface Layout {
  mode: LayoutMode;
  /** Width the menu occupies beside the content (0 in overlay mode). */
  menuWidth: number;
  /** Whether the menu shows icons and counts only. */
  compactMenu: boolean;
  /** Whether a hamburger button is needed to reach the menu. */
  showMenuButton: boolean;
}

export function computeLayout(width: number, collapsed: boolean): Layout {
  if (width < LAYOUT_BREAKPOINT) {
    return { mode: 'overlay', menuWidth: 0, compactMenu: false, showMenuButton: true };
  }
  return {
    mode: 'docked',
    menuWidth: collapsed ? MENU_WIDTH_COLLAPSED : MENU_WIDTH_EXPANDED,
    compactMenu: collapsed,
    showMenuButton: false,
  };
}
