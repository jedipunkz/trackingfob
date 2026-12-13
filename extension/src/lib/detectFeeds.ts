// Runs feed detection in the active tab via activeTab + scripting (no
// persistent content script).

import { collectFeedLinks, isScriptableUrl, normalizeFeedLinks, type FeedLink, type RawFeedLink } from './feedLinks';

export interface DetectionResult {
  pageUrl: string | null;
  pageTitle: string | null;
  feeds: FeedLink[];
  /** Why detection could not run, if it could not. */
  unavailable: string | null;
}

export async function detectFeedsInActiveTab(): Promise<DetectionResult> {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  const pageUrl = tab?.url ?? null;
  const pageTitle = tab?.title ?? null;
  if (!tab?.id || !isScriptableUrl(tab.url)) {
    return { pageUrl, pageTitle, feeds: [], unavailable: 'このページではフィードを検出できません。' };
  }
  try {
    const results = await chrome.scripting.executeScript({ target: { tabId: tab.id }, func: collectFeedLinks });
    const raw = (results[0]?.result ?? []) as RawFeedLink[];
    return { pageUrl, pageTitle, feeds: normalizeFeedLinks(Array.isArray(raw) ? raw : [], tab.url ?? ''), unavailable: null };
  } catch {
    return { pageUrl, pageTitle, feeds: [], unavailable: 'このページではフィードを検出できません。' };
  }
}
