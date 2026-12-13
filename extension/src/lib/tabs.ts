import { isSafeHttpUrl } from './articleHtml';

/** Opens an http(s) URL in a new browser tab. Other schemes are ignored. */
export function openExternal(url: string): void {
  const safe = isSafeHttpUrl(url);
  if (safe) void chrome.tabs.create({ url: safe });
}
