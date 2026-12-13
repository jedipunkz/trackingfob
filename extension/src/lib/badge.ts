/** Text for the action badge: empty when there is nothing unread, capped at "999+". */
export function formatBadgeText(unread: number | null | undefined): string {
  if (unread === null || unread === undefined || !Number.isFinite(unread) || unread <= 0) return '';
  if (unread > 999) return '999+';
  return String(Math.floor(unread));
}

/** Compact count for menu items (same cap as the badge). */
export function formatCount(n: number): string {
  if (n <= 0) return '';
  return n > 999 ? '999+' : String(n);
}
