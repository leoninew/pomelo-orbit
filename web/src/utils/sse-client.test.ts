import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/utils/api-error';
import { registerRequestTokenProvider } from '@/utils/request';
import { readEventStream } from './sse-client';

const { handleUnauthorized } = vi.hoisted(() => ({
  handleUnauthorized: vi.fn(),
}));

vi.mock('@/config', () => ({ default: { publicUrl: 'https://orbit.example.test' } }));
vi.mock('@/utils/handle-unauthorized', () => ({ handleUnauthorized }));

function mismatch(status?: number) {
  return new ApiError('mismatch', status, 'contract_mismatch', undefined, 'contract_mismatch');
}

function streamBody(chunks: string[]) {
  const encoder = new TextEncoder();
  return new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) {
        controller.enqueue(encoder.encode(chunk));
      }
      controller.close();
    },
  });
}

beforeEach(() => {
  registerRequestTokenProvider(() => 'stream-token');
});

afterEach(() => {
  registerRequestTokenProvider(null);
  vi.unstubAllGlobals();
  vi.useRealTimers();
  handleUnauthorized.mockReset();
});

describe('readEventStream', () => {
  it('cancels response.body when content-type is not text/event-stream', async () => {
    const cancel = vi.fn().mockResolvedValue(undefined);
    const badResponse = {
      ok: true,
      status: 200,
      headers: new Headers({ 'Content-Type': 'application/json' }),
      body: { cancel } as unknown as ReadableStream<Uint8Array>,
    } as unknown as Response;
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(badResponse));

    await expect(
      readEventStream({
        path: '/api/sse',
        timeout: {
          totalTimeoutMs: 5_000,
          onTimeout: () => new ApiError('timeout', undefined, 'request_timeout'),
        },
        networkErrorMessage: 'network',
        contentTypeError: mismatch,
        onData: vi.fn(),
      })
    ).rejects.toMatchObject({ status: 200, code: 'contract_mismatch' });

    expect(cancel).toHaveBeenCalledTimes(1);
  });

  it('supports rolling connect and inactivity timeouts', async () => {
    vi.useFakeTimers();
    const pendingFetch = vi.fn(
      (_url, { signal }: RequestInit) =>
        new Promise((_resolve, reject) => {
          signal?.addEventListener('abort', () => reject(signal.reason), { once: true });
        })
    );
    vi.stubGlobal('fetch', pendingFetch);

    const promise = readEventStream({
      path: '/api/sse',
      timeout: {
        connectTimeoutMs: 1_000,
        inactivityTimeoutMs: 2_000,
        onTimeout: () =>
          new ApiError('timed out', undefined, 'network_error', undefined, 'network'),
      },
      networkErrorMessage: 'interrupted',
      contentTypeError: mismatch,
      onData: vi.fn(),
    });
    const assertion = expect(promise).rejects.toMatchObject({
      message: 'timed out',
      code: 'network_error',
    });
    await vi.advanceTimersByTimeAsync(1_000);
    await assertion;
  });

  it('supports stop(), callback error isolation, custom abort, and unauthorized mapping', async () => {
    const cancelSpy = vi.fn();
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(new TextEncoder().encode('data: first\n\ndata: second\n\n'));
      },
      cancel: cancelSpy,
    });
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(new Response(body, { headers: { 'Content-Type': 'text/event-stream' } }))
    );
    const seen: string[] = [];
    await readEventStream({
      path: '/api/sse',
      timeout: {
        totalTimeoutMs: 5_000,
        onTimeout: () => new ApiError('timeout', undefined, 'request_timeout'),
      },
      networkErrorMessage: 'network',
      contentTypeError: mismatch,
      onData: (data, { stop }) => {
        seen.push(data);
        stop();
      },
    });
    expect(seen).toEqual(['first']);
    expect(cancelSpy).toHaveBeenCalledTimes(1);

    const boom = new TypeError('callback boom');
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(streamBody(['data: boom\n\n']), {
          headers: { 'Content-Type': 'text/event-stream' },
        })
      )
    );
    await expect(
      readEventStream({
        path: '/api/sse',
        timeout: {
          totalTimeoutMs: 5_000,
          onTimeout: () => new ApiError('timeout', undefined, 'request_timeout'),
        },
        networkErrorMessage: 'network',
        contentTypeError: mismatch,
        onData: (_data, { isolate }) => {
          isolate(() => {
            throw boom;
          });
        },
      })
    ).rejects.toBe(boom);

    const ext = new AbortController();
    ext.abort();
    await expect(
      readEventStream({
        path: '/api/sse',
        signal: ext.signal,
        timeout: {
          totalTimeoutMs: 5_000,
          onTimeout: () => new ApiError('timeout', undefined, 'request_timeout'),
        },
        networkErrorMessage: 'network',
        contentTypeError: mismatch,
        onExternalAbort: () => {
          throw new ApiError('stopped', undefined, 'request_aborted');
        },
        onData: vi.fn(),
      })
    ).rejects.toMatchObject({ code: 'request_aborted' });

    handleUnauthorized.mockReturnValueOnce(true);
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          Response.json(
            { code: 'unauthorized', error: 'Expired', requestId: 'req-1' },
            { status: 401 }
          )
        )
    );
    await expect(
      readEventStream({
        path: '/api/sse',
        timeout: {
          totalTimeoutMs: 5_000,
          onTimeout: () => new ApiError('timeout', undefined, 'request_timeout'),
        },
        networkErrorMessage: 'network',
        contentTypeError: mismatch,
        onUnauthorized: (err, handled) =>
          handled ? new ApiError('Session expired.', err.status, err.code, err.requestId) : err,
        onData: vi.fn(),
      })
    ).rejects.toMatchObject({ message: 'Session expired.', status: 401, requestId: 'req-1' });
    expect(handleUnauthorized).toHaveBeenCalledWith('stream-token');
  });
});
