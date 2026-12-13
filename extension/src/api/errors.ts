// API error representation shared by the service worker and UI pages.
// It must stay structured-cloneable so it can cross chrome.runtime messaging.

export interface ApiErrorData {
  /** HTTP status, or 0 for network / configuration errors. */
  status: number;
  /** Error code from the server (snake_case HTTP status name) or a client-side code. */
  code: string;
  message: string;
  details: string[];
}

export class ApiError extends Error implements ApiErrorData {
  readonly status: number;
  readonly code: string;
  readonly details: string[];

  constructor(status: number, code: string, message: string, details: string[] = []) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
  }

  toJSON(): ApiErrorData {
    return { status: this.status, code: this.code, message: this.message, details: this.details };
  }

  static from(data: ApiErrorData): ApiError {
    return new ApiError(data.status, data.code, data.message, data.details);
  }
}

/** Client-side error codes (never returned by the server). */
export const CLIENT_ERROR = {
  network: 'network_error',
  notConfigured: 'not_configured',
  notLoggedIn: 'not_logged_in',
  invalidResponse: 'invalid_response',
} as const;

const STATUS_CODES: Record<number, string> = {
  400: 'bad_request',
  401: 'unauthorized',
  403: 'forbidden',
  404: 'not_found',
  409: 'conflict',
  413: 'request_entity_too_large',
  422: 'unprocessable_entity',
  423: 'locked',
  429: 'too_many_requests',
  500: 'internal_server_error',
  502: 'bad_gateway',
  503: 'service_unavailable',
  504: 'gateway_timeout',
};

export function statusCodeName(status: number): string {
  return STATUS_CODES[status] ?? `http_${status}`;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/**
 * Builds an ApiError from a non-2xx response body. Falls back to the status
 * name when the body is not the documented `{"error": {...}}` shape.
 */
export function parseErrorBody(status: number, bodyText: string): ApiError {
  let parsed: unknown;
  try {
    parsed = bodyText ? JSON.parse(bodyText) : undefined;
  } catch {
    parsed = undefined;
  }
  if (isRecord(parsed) && isRecord(parsed.error)) {
    const e = parsed.error;
    const code = typeof e.code === 'string' && e.code ? e.code : statusCodeName(status);
    const message = typeof e.message === 'string' ? e.message : '';
    const details = Array.isArray(e.details) ? e.details.filter((d): d is string => typeof d === 'string') : [];
    return new ApiError(status, code, message, details);
  }
  return new ApiError(status, statusCodeName(status), bodyText.slice(0, 200) || `HTTP ${status}`);
}

/** Japanese, user-facing description of an error. */
export function describeError(err: unknown): string {
  if (!(err instanceof ApiError)) {
    return err instanceof Error ? err.message : String(err);
  }
  switch (err.code) {
    case CLIENT_ERROR.network:
      return 'サーバーに接続できません。ネットワークとサーバー URL を確認してください。';
    case CLIENT_ERROR.notConfigured:
      return 'サーバー URL が設定されていません。設定画面で設定してください。';
    case CLIENT_ERROR.notLoggedIn:
      return 'ログインしていません。設定画面からログインしてください。';
    case CLIENT_ERROR.invalidResponse:
      return 'サーバーの応答を解釈できませんでした。';
  }
  const suffix = err.details.length > 0 ? ` (${err.details.join(', ')})` : '';
  switch (err.status) {
    case 400:
      return `リクエストが不正です。${suffix}`;
    case 401:
      return 'メールアドレスまたはパスワードが正しくないか、ログインの有効期限が切れました。';
    case 403:
      return 'この操作を行う権限がありません。';
    case 404:
      return '対象が見つかりません。';
    case 409:
      return `競合が発生しました: ${err.message || '既に存在します'}${suffix}`;
    case 413:
      return 'ファイルが大きすぎます (上限 2 MiB)。';
    case 422:
      return `入力内容を確認してください: ${err.message || '検証エラー'}${suffix}`;
    case 423:
      return 'ログイン失敗が続いたためアカウントが一時的にロックされています。しばらくしてから再試行してください。';
    case 429:
      return 'リクエストが多すぎます。しばらくしてから再試行してください。';
    case 503:
      return 'サーバーが一時的に利用できません。';
    default:
      return `エラーが発生しました (HTTP ${err.status}): ${err.message}`;
  }
}
