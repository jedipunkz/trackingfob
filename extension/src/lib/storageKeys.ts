// chrome.storage.local keys. Only the refresh token is a secret; the access
// token is never persisted (design 6.4).
export const STORAGE_KEYS = {
  serverUrl: 'serverUrl',
  refreshToken: 'refreshToken',
  user: 'user',
  menuExpanded: 'ui.menuExpanded',
  menuCollapsed: 'ui.menuCollapsed',
  entryFilter: 'ui.entryFilter',
} as const;
