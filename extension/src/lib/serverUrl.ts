// Validation and normalization of the user-supplied server URL.

export type ServerUrlResult = { ok: true; url: string; origin: string } | { ok: false; error: string };

/**
 * Accepts "https://host[:port][/prefix]" and returns it normalized without a
 * trailing slash and without a trailing "/api/v1" (the client appends it).
 */
export function normalizeServerUrl(input: string): ServerUrlResult {
  const trimmed = input.trim();
  if (!trimmed) return { ok: false, error: 'サーバー URL を入力してください。' };
  let url: URL;
  try {
    url = new URL(trimmed);
  } catch {
    return { ok: false, error: 'URL の形式が正しくありません。' };
  }
  if (url.protocol !== 'https:') return { ok: false, error: 'https:// で始まる URL を指定してください。' };
  if (url.username || url.password) return { ok: false, error: 'URL に認証情報を含めないでください。' };
  if (url.search || url.hash) return { ok: false, error: 'クエリやフラグメントは指定できません。' };
  if (!url.hostname) return { ok: false, error: 'ホスト名がありません。' };
  let path = url.pathname.replace(/\/+$/, '');
  path = path.replace(/\/api\/v1$/, '');
  return { ok: true, url: `${url.origin}${path}`, origin: url.origin };
}

/** Match pattern for chrome.permissions.request covering only this origin. */
export function originPermissionPattern(origin: string): string {
  const u = new URL(origin);
  // Match patterns do not include ports; the host match applies to any port.
  return `${u.protocol}//${u.hostname}/*`;
}

const HOSTNAME_RE = /^(?=.{1,253}$)(?!-)[a-z0-9-]{1,63}(?<!-)(\.(?!-)[a-z0-9-]{1,63}(?<!-))+$/i;

/** Validates a Mastodon instance hostname (no scheme, port or path). Empty = unset. */
export function validateHostname(input: string): { ok: true; value: string } | { ok: false; error: string } {
  const v = input.trim().toLowerCase();
  if (v === '') return { ok: true, value: '' };
  if (v.includes('/') || v.includes(':') || v.includes('@')) {
    return { ok: false, error: 'ホスト名のみを入力してください (例: mstdn.jp)。' };
  }
  if (!HOSTNAME_RE.test(v)) return { ok: false, error: 'ホスト名の形式が正しくありません。' };
  return { ok: true, value: v };
}
