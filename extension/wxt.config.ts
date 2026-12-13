import { defineConfig } from 'wxt';

// Content Security Policy for extension pages: no remote or inline scripts.
const EXTENSION_PAGES_CSP = "script-src 'self'; object-src 'self'; base-uri 'none';";

// CSP for the sandboxed article viewer. Article HTML is rendered only there.
// Scripts are limited to the viewer's own bundle, so inline scripts or event
// handlers that slip through server-side sanitization never run.
const SANDBOX_CSP = [
  'sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox',
  "default-src 'none'",
  "script-src 'self'",
  "style-src 'self' 'unsafe-inline'",
  'img-src https: http: data:',
  'media-src https: http:',
  'font-src https: data:',
  "frame-src 'none'",
  "child-src 'none'",
  "form-action 'none'",
  "base-uri 'none'",
].join('; ');

export default defineConfig({
  srcDir: 'src',
  modules: ['@wxt-dev/module-svelte'],
  svelte: {
    vite: { compilerOptions: { runes: true } },
  },
  imports: false,
  manifest: {
    name: 'trackingfob',
    description: 'trackingfob RSS リーダー (サイドパネル)',
    minimum_chrome_version: '116',
    permissions: ['storage', 'alarms', 'sidePanel', 'activeTab', 'scripting'],
    optional_host_permissions: ['https://*/*'],
    action: {
      default_title: 'trackingfob',
    },
    content_security_policy: {
      extension_pages: EXTENSION_PAGES_CSP,
      sandbox: SANDBOX_CSP,
    },
  },
});
