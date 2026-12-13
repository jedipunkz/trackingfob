// Sandboxed article viewer. Runs with an opaque origin and no extension APIs;
// it only receives sanitized HTML from the side panel and reports its height.
import './style.css';
import { cleanArticleHtml, isSafeHttpUrl } from '../../lib/articleHtml';
import { isToViewer, type FromViewer } from '../../lib/frameProtocol';

const container = document.getElementById('content') as HTMLElement;

function post(msg: FromViewer): void {
  // The parent is an extension page; the message carries no sensitive data.
  window.parent.postMessage(msg, '*');
}

let lastHeight = 0;
function reportHeight(): void {
  const h = Math.ceil(document.documentElement.scrollHeight);
  if (h !== lastHeight) {
    lastHeight = h;
    post({ type: 'height', height: h });
  }
}

new ResizeObserver(reportHeight).observe(document.body);

window.addEventListener('message', (e) => {
  if (e.source !== window.parent || !isToViewer(e.data)) return;
  container.replaceChildren(cleanArticleHtml(document, e.data.html, e.data.baseUrl ?? undefined));
  for (const img of Array.from(container.querySelectorAll('img'))) img.addEventListener('load', reportHeight);
  reportHeight();
});

document.addEventListener('click', (e) => {
  const target = e.target instanceof Element ? e.target.closest('a[href]') : null;
  if (!target) return;
  e.preventDefault();
  const url = isSafeHttpUrl(target.getAttribute('href') ?? '');
  if (url) post({ type: 'open', url });
});

post({ type: 'ready' });
