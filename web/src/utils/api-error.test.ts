import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios';
import { describe, expect, it } from 'vitest';
import { ApiError, isAbortError, isHttpErrorResponse, toApiError } from './api-error';

describe('api-error', () => {
  it('validates HTTP error payloads and normalizes contract mismatches', () => {
    expect(
      isHttpErrorResponse({ code: 'bad_request', error: 'Invalid input', requestId: 'req-1' })
    ).toBe(true);
    expect(isHttpErrorResponse({ message: 'missing contract' })).toBe(false);

    const parsed = toApiError(400, {
      code: 'bad_request',
      error: 'Invalid input',
      requestId: 'req-1',
    });
    expect(parsed).toBeInstanceOf(ApiError);
    expect(parsed).toMatchObject({
      message: 'Invalid input',
      status: 400,
      code: 'bad_request',
      requestId: 'req-1',
      kind: 'api',
    });

    expect(toApiError(502, '<html>bad gateway</html>')).toMatchObject({
      code: 'contract_mismatch',
      kind: 'contract_mismatch',
      status: 502,
    });
  });

  it('recognizes axios cancellation, AbortError, and request_aborted', () => {
    const config = { headers: {} } as InternalAxiosRequestConfig;
    const canceled = new axios.CanceledError('aborted', AxiosError.ERR_CANCELED, config, {});
    expect(isAbortError(canceled)).toBe(true);
    expect(isAbortError(new DOMException('aborted', 'AbortError'))).toBe(true);
    expect(isAbortError({ name: 'CanceledError' })).toBe(true);
    expect(isAbortError({ code: 'ERR_CANCELED' })).toBe(true);
    expect(isAbortError({ code: 'request_aborted' })).toBe(true);
    expect(isAbortError(new Error('network'))).toBe(false);
    expect(isAbortError(null)).toBe(false);
  });
});
