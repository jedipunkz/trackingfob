// Optional smoke test: loads the built extension in Playwright Chromium against
// the mock API and captures side panel screenshots at two widths.
// Usage: npm run build && node tests/e2e/smoke.mjs [outDir]
import { mkdirSync, mkdtempSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { startMockServer } from './mock-server.mjs';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const extensionPath = resolve('.output/chrome-mv3');
const outDir = resolve(process.argv[2] ?? 'test-results');
mkdirSync(outDir, { recursive: true });

const failures = [];
const check = (cond, msg) => {
  if (!cond) failures.push(msg);
  console.log(`${cond ? 'ok  ' : 'FAIL'} ${msg}`);
};

const mock = await startMockServer();
const context = await chromium.launchPersistentContext(mkdtempSync(join(tmpdir(), 'tf-e2e-')), {
  channel: 'chromium',
  headless: true,
  args: [`--disable-extensions-except=${extensionPath}`, `--load-extension=${extensionPath}`],
});

try {
  let [worker] = context.serviceWorkers();
  worker ??= await context.waitForEvent('serviceworker');
  const extensionId = new URL(worker.url()).host;
  console.log('extension id', extensionId);

  const manifest = await worker.evaluate(() => chrome.runtime.getManifest());
  check(JSON.stringify(manifest.permissions) === JSON.stringify(['storage', 'alarms', 'sidePanel', 'activeTab', 'scripting']), 'manifest permissions');
  check(JSON.stringify(manifest.optional_host_permissions) === JSON.stringify(['https://*/*']), 'optional host permissions');
  check(!('host_permissions' in manifest), 'no static host permissions');

  // Seed a logged-in session directly (the options page only accepts https URLs).
  await worker.evaluate(
    ([serverUrl, user]) => chrome.storage.local.set({ serverUrl, refreshToken: 'refresh-0', user }),
    [mock.url, mock.user],
  );

  // Badge from /unread-count.
  await worker.evaluate(() => chrome.runtime.sendMessage({ type: 'badge/refresh' }).catch(() => undefined));
  const page = await context.newPage();
  await page.setViewportSize({ width: 400, height: 760 });
  await page.goto(`chrome-extension://${extensionId}/sidepanel.html`);
  await page.evaluate(() => chrome.runtime.sendMessage({ type: 'badge/refresh' }));
  const badge = await worker.evaluate(() => chrome.action.getBadgeText({}));
  check(badge === '999+', `badge text is "999+" (got "${badge}")`);
  const stored = await worker.evaluate(() => chrome.storage.local.get(null));
  check(!JSON.stringify(stored).includes('access-'), 'access token is not persisted in storage');

  // Narrow: overlay menu behind a hamburger button.
  await page.getByRole('heading', { name: 'すべて' }).waitFor();
  await page.getByText('記事タイトル 1000').first().waitFor();
  check((await page.locator('[data-layout="overlay"]').count()) === 1, 'width 400: overlay layout');
  check(await page.getByRole('button', { name: 'メニューを開く' }).isVisible(), 'width 400: hamburger button visible');
  await page.screenshot({ path: join(outDir, 'sidepanel-400.png') });
  await page.getByRole('button', { name: 'メニューを開く' }).click();
  await page.getByRole('dialog', { name: 'メニュー' }).waitFor();
  await page.screenshot({ path: join(outDir, 'sidepanel-400-menu-open.png') });
  await page.keyboard.press('Escape');
  check((await page.getByRole('dialog', { name: 'メニュー' }).count()) === 0, 'Escape closes the overlay menu');

  // Wide: docked menu.
  await page.setViewportSize({ width: 600, height: 760 });
  await page.locator('[data-layout="docked"]').waitFor();
  check(await page.getByRole('button', { name: 'メニューを開く' }).count() === 0, 'width 600: no hamburger');
  await page.waitForTimeout(300);
  const menuWidth = await page.locator('.menu-docked').evaluate((el) => el.getBoundingClientRect().width);
  check(Math.round(menuWidth) === 200, `width 600: docked menu is 200px (got ${menuWidth})`);
  await page.getByRole('button', { name: /Tech を開く/ }).click();
  await page.screenshot({ path: join(outDir, 'sidepanel-600.png') });

  // Edit mode: drag & drop folders and subscriptions (HTML Drag and Drop API).
  await page.getByRole('button', { name: '編集', exact: true }).click();
  // Folder rows contain <option> elements with every folder name, so match the name row itself.
  await page.locator('.folder-edit', { hasText: 'ニュース' }).dragTo(page.locator('.folder-edit', { hasText: 'Tech' }), {
    targetPosition: { x: 20, y: 2 },
  });
  await page.waitForTimeout(300);
  check(mock.log.some((l) => l.startsWith('PUT /folders/order') && l.includes('"folder_ids":["f-news","f-tech"]')), 'dragging a folder sends PUT /folders/order');
  await page.locator('li.sub', { hasText: '個人ブログ' }).dragTo(page.locator('.folder-edit', { hasText: 'Tech' }));
  await page.waitForTimeout(300);
  check(mock.log.some((l) => l.startsWith('PATCH /subscriptions/s4') && l.includes('"folder_id":"f-tech"')), 'dragging a subscription onto a folder sends PATCH folder_id');
  check(mock.log.some((l) => l.startsWith('PUT /folders/f-tech/subscriptions/order') && l.includes('"s4"')), 'and PUT the folder subscription order');
  await page.screenshot({ path: join(outDir, 'sidepanel-600-edit.png') });
  await page.getByRole('button', { name: '編集を終了' }).click();

  // Collapse to icons + counts.
  await page.getByRole('button', { name: 'メニューを折りたたむ' }).click();
  await page.waitForTimeout(250);
  const collapsedWidth = await page.locator('.menu-docked').evaluate((el) => el.getBoundingClientRect().width);
  check(Math.round(collapsedWidth) === 56, `collapsed menu is 56px (got ${collapsedWidth})`);
  await page.screenshot({ path: join(outDir, 'sidepanel-600-collapsed.png') });
  await page.getByRole('button', { name: 'メニューを広げる' }).click();

  // Infinite scroll loads the second page.
  await page.locator('.scroller').evaluate((el) => (el.scrollTop = el.scrollHeight));
  await page.getByText('記事タイトル 941').waitFor({ timeout: 5000 });
  check(true, 'infinite scroll loaded page 2');

  // Entry detail with the sandboxed article frame.
  await page.locator('.scroller').evaluate((el) => (el.scrollTop = 0));
  await page.getByText('記事タイトル 1000').first().click();
  const frame = page.frameLocator('iframe[title="記事本文"]');
  await frame.getByText('本文の段落です').waitFor({ timeout: 5000 });
  check(true, 'article rendered inside sandbox iframe');
  check((await frame.getByText('PWNED').count()) === 0, 'scripts/handlers in article did not run');
  const sandboxAttr = await page.locator('iframe[title="記事本文"]').getAttribute('sandbox');
  check(sandboxAttr === 'allow-scripts allow-popups allow-popups-to-escape-sandbox', 'iframe sandbox attribute');
  const frameOrigin = await page.frames().find((f) => f.url().endsWith('/sandbox.html'))?.evaluate(() => window.origin);
  check(frameOrigin === 'null', `sandbox page has an opaque origin (got ${frameOrigin})`);
  check(mock.log.some((l) => l.startsWith('PUT /entries/state')), 'opening an entry marks it read');
  await page.waitForTimeout(500);
  await page.screenshot({ path: join(outDir, 'sidepanel-600-detail.png') });

  // Recommendations.
  await page.getByRole('button', { name: '一覧へ戻る' }).click();
  await page.getByRole('button', { name: /おすすめ/ }).first().click();
  await page.getByText('候補ブログ').waitFor();
  check(await page.getByText('購読中の『Go ブログ』『Rust Weekly』がリンク').isVisible(), 'recommendation reason shown');
  await page.screenshot({ path: join(outDir, 'sidepanel-600-recommendations.png'), fullPage: true });

  // Options page renders for an admin.
  const options = await context.newPage();
  await options.setViewportSize({ width: 800, height: 1200 });
  await options.goto(`chrome-extension://${extensionId}/options.html`);
  await options.getByRole('heading', { name: '招待管理' }).waitFor();
  check(true, 'options page shows invite management for admins');
  await options.screenshot({ path: join(outDir, 'options.png'), fullPage: true });

  // Popup page (opened as a tab, so feed detection reports "unavailable").
  const popup = await context.newPage();
  await popup.setViewportSize({ width: 360, height: 400 });
  await popup.goto(`chrome-extension://${extensionId}/popup.html`);
  await popup.getByText('未読').waitFor();
  await popup.waitForTimeout(300);
  await popup.screenshot({ path: join(outDir, 'popup.png') });
} finally {
  await context.close();
  await mock.close();
}

console.log(`screenshots: ${outDir}`);
if (failures.length > 0) {
  console.error(`${failures.length} check(s) failed`);
  process.exit(1);
}
