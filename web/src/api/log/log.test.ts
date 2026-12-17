// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { LogStreamEvent } from '@/gen/proto/orbit/v1/common/log_stream';
import { logResourceKey, readLogStream } from './log';

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ syncToken: () => 'test-token' }) }));
const { unauthorized } = vi.hoisted(() => ({ unauthorized: vi.fn() }));
vi.mock('@/utils/handle-unauthorized', () => ({ handleUnauthorized: unauthorized }));

afterEach(() => {
  vi.unstubAllGlobals();
  unauthorized.mockReset();
});

describe('logResourceKey', () => {
  it('includes kind and sorts query params stably', () => {
    const fileKey = logResourceKey({
      projectId: 'p1',
      path: '/log',
      kind: 'file',
      params: { b: '2', a: '1' },
    });
    const reorderedFileKey = logResourceKey({
      projectId: 'p1',
      path: '/log',
      kind: 'file',
      params: { a: '1', b: '2' },
    });
    const containerKey = logResourceKey({
      projectId: 'p1',
      path: '/log',
      kind: 'container',
      params: { a: '1', b: '2' },
    });
    expect(fileKey).toBe(reorderedFileKey);
    expect(fileKey).not.toBe(containerKey);
  });
});

describe('readLogStream', () => {
  it('uses Bearer auth, case-insensitive content-type, and decodes arbitrary byte boundaries', async () => {
    const raw = new TextEncoder().encode(
      ': heartbeat\r\n\r\ndata: {"type":"ready","source_id":"source","message":"中文"}\r\n\r\ndata: {"type":"complete"}\n\n'
    );
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        for (const byte of raw) {
          controller.enqueue(new Uint8Array([byte]));
        }
        controller.close();
      },
    });
    const fetchMock = vi
      .fn()
      .mockResolvedValue(
        new Response(body, { headers: { 'Content-Type': 'TEXT/EVENT-STREAM; charset=utf-8' } })
      );
    vi.stubGlobal('fetch', fetchMock);
    const events: LogStreamEvent[] = [];
    await readLogStream(
      { projectId: 'project-1', path: '/log', kind: 'file' },
      'cursor',
      new AbortController().signal,
      (event) => events.push(event)
    );
    expect(events.map((event) => event.type)).toEqual(['ready', 'complete']);
    expect(events[0]?.message).toBe('中文');
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('cursor=cursor'),
      expect.objectContaining({
        headers: { Accept: 'text/event-stream', Authorization: 'Bearer test-token' },
      })
    );
  });

  it('aborts immediately when signal is already aborted without calling fetch', async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);
    const controller = new AbortController();
    controller.abort();
    await expect(
      readLogStream(
        { projectId: 'project-1', path: '/log', kind: 'file' },
        '',
        controller.signal,
        vi.fn()
      )
    ).rejects.toBeDefined();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('cancels response body on content-type mismatch and classifies size_limit as contract_mismatch', async () => {
    const cancel = vi.fn().mockResolvedValue(undefined);
    const mockBody = { cancel } as unknown as ReadableStream<Uint8Array>;
    const badResponse = {
      ok: true,
      status: 200,
      headers: new Headers({ 'Content-Type': 'text/plain' }),
      body: mockBody,
    } as unknown as Response;
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(badResponse));
    await expect(
      readLogStream(
        { projectId: 'project-1', path: '/log', kind: 'file' },
        '',
        new AbortController().signal,
        vi.fn()
      )
    ).rejects.toMatchObject({ kind: 'contract_mismatch' });
    expect(cancel).toHaveBeenCalledTimes(1);

    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(`:${'a'.repeat(2 * 1024 * 1024 + 5)}\n`, {
          headers: { 'Content-Type': 'text/event-stream' },
        })
      )
    );
    await expect(
      readLogStream(
        { projectId: 'project-1', path: '/log', kind: 'file' },
        '',
        new AbortController().signal,
        vi.fn()
      )
    ).rejects.toMatchObject({ kind: 'contract_mismatch' });
  });

  it('normalizes HTTP authorization errors before streaming', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          new Response(
            JSON.stringify({ code: 'unauthorized', error: 'Expired', requestId: 'request-1' }),
            { status: 401, headers: { 'Content-Type': 'application/json' } }
          )
        )
    );
    await expect(
      readLogStream(
        { projectId: 'project-1', path: '/log', kind: 'file' },
        '',
        new AbortController().signal,
        vi.fn()
      )
    ).rejects.toMatchObject({ status: 401, code: 'unauthorized', requestId: 'request-1' });
    expect(unauthorized).toHaveBeenCalledExactlyOnceWith('test-token');
  });

  it('associates an authorization error event with the stream token', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response('data: {"type":"error","http_status":401,"message":"Expired"}\n\n', {
          headers: { 'Content-Type': 'text/event-stream' },
        })
      )
    );
    const onEvent = vi.fn();
    await readLogStream(
      { projectId: 'project-1', path: '/log', kind: 'file' },
      '',
      new AbortController().signal,
      onEvent
    );
    expect(unauthorized).toHaveBeenCalledExactlyOnceWith('test-token');
    expect(onEvent).toHaveBeenCalledWith(
      expect.objectContaining({ type: 'error', http_status: 401 })
    );
  });
});
