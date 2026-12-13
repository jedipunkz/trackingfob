import { defineBackground } from 'wxt/utils/define-background';
import { createWorker, isTrustedSender } from '../background/worker';
import { isWorkerRequest } from '../lib/messages';

const BADGE_ALARM = 'unread-count';
const BADGE_PERIOD_MINUTES = 5;

export default defineBackground({
  type: 'module',
  main() {
    const worker = createWorker({
      storage: {
        get: (keys) => chrome.storage.local.get(keys),
        set: (items) => chrome.storage.local.set(items),
        remove: (keys) => chrome.storage.local.remove(keys),
      },
      fetch: (input, init) => fetch(input, init),
      setBadgeText: (text) => chrome.action.setBadgeText({ text }),
      hasOriginPermission: (pattern) => chrome.permissions.contains({ origins: [pattern] }),
    });

    const ensureAlarm = async () => {
      const existing = await chrome.alarms.get(BADGE_ALARM);
      if (!existing) await chrome.alarms.create(BADGE_ALARM, { periodInMinutes: BADGE_PERIOD_MINUTES, delayInMinutes: 0.1 });
    };

    chrome.runtime.onInstalled.addListener(() => {
      void chrome.action.setBadgeBackgroundColor({ color: '#d93025' });
      // The action opens the popup; the side panel is opened from there.
      void chrome.sidePanel.setPanelBehavior({ openPanelOnActionClick: false });
      void ensureAlarm();
      void worker.updateBadge();
    });

    chrome.runtime.onStartup.addListener(() => {
      void ensureAlarm();
      void worker.updateBadge();
    });

    chrome.alarms.onAlarm.addListener((alarm) => {
      if (alarm.name === BADGE_ALARM) void worker.updateBadge();
    });

    const extensionOrigin = chrome.runtime.getURL('');
    chrome.runtime.onMessage.addListener((message: unknown, sender, sendResponse) => {
      if (!isTrustedSender(sender, chrome.runtime.id, extensionOrigin) || !isWorkerRequest(message)) return false;
      void worker.handle(message).then(sendResponse);
      return true; // keep the channel open for the async response
    });

    void ensureAlarm();
  },
});
