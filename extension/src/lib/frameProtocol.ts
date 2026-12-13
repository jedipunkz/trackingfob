// postMessage protocol between the side panel and the sandboxed article viewer.

export type ToViewer = { type: 'render'; html: string; baseUrl: string | null };
export type FromViewer = { type: 'ready' } | { type: 'height'; height: number } | { type: 'open'; url: string };

export function isFromViewer(v: unknown): v is FromViewer {
  if (typeof v !== 'object' || v === null) return false;
  const m = v as Record<string, unknown>;
  switch (m.type) {
    case 'ready':
      return true;
    case 'height':
      return typeof m.height === 'number' && Number.isFinite(m.height);
    case 'open':
      return typeof m.url === 'string';
    default:
      return false;
  }
}

export function isToViewer(v: unknown): v is ToViewer {
  if (typeof v !== 'object' || v === null) return false;
  const m = v as Record<string, unknown>;
  return m.type === 'render' && typeof m.html === 'string' && (m.baseUrl === null || typeof m.baseUrl === 'string');
}
