import axios from 'axios';

/**
 * API 错误契约。
 */
export interface HttpErrorResponse {
  code: string;
  error: string;
  requestId: string;
}

export type ApiErrorKind = 'api' | 'contract_mismatch' | 'network';

export class ApiError extends Error {
  constructor(
    message: string,
    public status?: number,
    public code?: string,
    public requestId?: string,
    public kind: ApiErrorKind = 'api'
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export function isAbortError(error: unknown): boolean {
  if (axios.isCancel(error)) {
    return true;
  }
  if (!error || typeof error !== 'object') {
    return false;
  }
  const { name, code } = error as { name?: unknown; code?: unknown };
  return (
    name === 'AbortError' ||
    name === 'CanceledError' ||
    code === 'ERR_CANCELED' ||
    code === 'request_aborted'
  );
}

export function isHttpErrorResponse(value: unknown): value is HttpErrorResponse {
  if (typeof value !== 'object' || value === null) {
    return false;
  }
  const response = value as Record<string, unknown>;
  return [response.code, response.error, response.requestId].every(
    (item) => typeof item === 'string' && item.trim() !== ''
  );
}

export function toApiError(status: number | undefined, value: unknown): ApiError {
  if (isHttpErrorResponse(value)) {
    return new ApiError(value.error, status, value.code, value.requestId);
  }
  return new ApiError(
    '服务响应格式异常',
    status,
    'contract_mismatch',
    undefined,
    'contract_mismatch'
  );
}
