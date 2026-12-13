// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest';
import { cleanArticleHtml } from '../../src/lib/articleHtml';
import { isFromViewer, isToViewer } from '../../src/lib/frameProtocol';

function render(html: string, base = 'https://blog.example.com/posts/1'): string {
  const div = document.createElement('div');
  div.appendChild(cleanArticleHtml(document, html, base));
  return div.innerHTML;
}

describe('cleanArticleHtml', () => {
  it('removes scripts, frames, forms and event handlers', () => {
    const out = render(
      '<p onclick="x()">hi<script>alert(1)</script></p><iframe title="x"></iframe><form><input></form><img src="/a.png" onerror="x()">',
    );
    expect(out).not.toMatch(/script|iframe|form|input|onclick|onerror/i);
    expect(out).toContain('<p>hi</p>');
  });

  it('resolves relative URLs and drops javascript: links', () => {
    const out = render('<a href="../x">rel</a><a href="javascript:alert(1)">js</a><img src="img.png" srcset="a.png 2x">');
    expect(out).toContain('href="https://blog.example.com/x"');
    expect(out).toContain('target="_blank"');
    expect(out).toContain('rel="noopener noreferrer"');
    expect(out).not.toContain('javascript:');
    expect(out).toContain('src="https://blog.example.com/posts/img.png"');
    expect(out).not.toContain('srcset');
    expect(out).toContain('loading="lazy"');
  });
});

describe('frame protocol guards', () => {
  it('validates messages', () => {
    expect(isToViewer({ type: 'render', html: '<p>', baseUrl: null })).toBe(true);
    expect(isToViewer({ type: 'render', html: 1 })).toBe(false);
    expect(isFromViewer({ type: 'height', height: 100 })).toBe(true);
    expect(isFromViewer({ type: 'height', height: 'x' })).toBe(false);
    expect(isFromViewer({ type: 'open', url: 'https://a' })).toBe(true);
    expect(isFromViewer({ type: 'other' })).toBe(false);
    expect(isFromViewer(null)).toBe(false);
  });
});
