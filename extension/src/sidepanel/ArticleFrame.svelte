<script lang="ts">
  // Renders article HTML inside the sandboxed viewer page (never in this page's DOM).
  import { isFromViewer, type ToViewer } from '../lib/frameProtocol';
  import { openExternal } from '../lib/tabs';

  let { html, baseUrl }: { html: string; baseUrl: string | null } = $props();

  let frame = $state<HTMLIFrameElement | null>(null);
  let ready = $state(false);
  let height = $state(120);
  const src = chrome.runtime.getURL('/sandbox.html');

  function send(): void {
    if (!frame?.contentWindow || !ready) return;
    const msg: ToViewer = { type: 'render', html, baseUrl };
    // The sandboxed frame has an opaque origin, so "*" is the only valid target.
    frame.contentWindow.postMessage(msg, '*');
  }

  $effect(() => {
    // Re-render whenever the content changes or the viewer becomes ready.
    void html;
    void baseUrl;
    if (ready) send();
  });

  $effect(() => {
    const onMessage = (e: MessageEvent) => {
      if (!frame || e.source !== frame.contentWindow || !isFromViewer(e.data)) return;
      const msg = e.data;
      if (msg.type === 'ready') ready = true;
      else if (msg.type === 'height') height = Math.max(40, Math.min(msg.height, 200_000));
      else if (msg.type === 'open') openExternal(msg.url);
    };
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
  });
</script>

<iframe
  bind:this={frame}
  {src}
  title="記事本文"
  sandbox="allow-scripts allow-popups allow-popups-to-escape-sandbox"
  referrerpolicy="no-referrer"
  style:height="{height}px"
></iframe>

<style>
  iframe {
    display: block;
    width: 100%;
    border: none;
    background: transparent;
  }
</style>
