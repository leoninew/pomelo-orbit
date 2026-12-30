// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LogStreamEvent } from '@/gen/proto/orbit/v1/common/log_stream';
import { registerRequestTokenProvider } from '@/utils/request';
import { logResourceKey, readLogStream } from './log';

const { unauthorized } = vi.hoisted(() => ({ unauthorized: vi.fn() }));
vi.mock('@/utils/handle-unauthorized', () => ({ handleUnauthorized: unauthorized }));

beforeEach(() => {
  registerRequestTokenProvider(() => 'test-token');
});

afterEach(() => {
  registerRequestTokenProvider(null);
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
