// Defense-in-depth cleanup of article HTML inside the sandboxed viewer.
// The server already sanitizes with bluemonday and the sandbox CSP blocks
// scripts; this additionally removes active content and fixes up links.

const REMOVE_SELECTOR = 'script, style, iframe, frame, frameset, object, embed, applet, form, input, button, textarea, select, link, meta, base, noscript, template';
const URL_ATTRS = ['href', 'src', 'poster'];

export function isSafeHttpUrl(value: string, base?: string): string | null {
  try {
    const u = new URL(value, base);
    return u.protocol === 'https:' || u.protocol === 'http:' ? u.toString() : null;
  } catch {
    return null;
  }
}

/** Returns a cleaned fragment built from `html`, with URLs resolved against `baseUrl`. */
export function cleanArticleHtml(doc: Document, html: string, baseUrl: string | undefined): DocumentFragment {
  // <template> content lives in an inert document: nothing loads and no
  // event handler can fire while the markup is being cleaned.
  const template = doc.createElement('template');
  template.innerHTML = html;
  const body = template.content;
  for (const el of Array.from(body.querySelectorAll(REMOVE_SELECTOR))) el.remove();
  for (const el of Array.from(body.querySelectorAll('*'))) {
    for (const attr of Array.from(el.attributes)) {
      const name = attr.name.toLowerCase();
      const dangerousStyle = name === 'style' && /expression|javascript:/i.test(attr.value);
      if (name.startsWith('on') || name === 'srcdoc' || name === 'formaction' || dangerousStyle) {
        el.removeAttribute(attr.name);
        continue;
      }
      if (name === 'srcset') {
        el.removeAttribute(attr.name);
        continue;
      }
      if (URL_ATTRS.includes(name)) {
        const resolved = isSafeHttpUrl(attr.value, baseUrl);
        if (resolved === null && !(name === 'src' && attr.value.startsWith('data:image/'))) {
          el.removeAttribute(attr.name);
        } else if (resolved !== null) {
          el.setAttribute(attr.name, resolved);
        }
      }
    }
    if (el.tagName === 'A') {
      el.setAttribute('target', '_blank');
      el.setAttribute('rel', 'noopener noreferrer');
    }
    if (el.tagName === 'IMG') el.setAttribute('loading', 'lazy');
  }
  return doc.importNode(body, true);
}
