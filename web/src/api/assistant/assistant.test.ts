import { afterEach, describe, expect, it, vi } from 'vitest';
import type { AssistantTurnReq } from '@/gen/proto/orbit/v1/assistant/assistant';
import { assistantApi } from './assistant';

vi.mock('@/config', () => ({ default: { publicUrl: 'https://orbit.example.test' } }));
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ syncToken: () => 'test-token' }) }));
vi.mock('@/utils/handle-unauthorized', () => ({ handleUnauthorized: vi.fn() }));

const turn: AssistantTurnReq = {
  messages: [{ role: 'user', content: 'Check the build', tool_calls: [] }],
  conversation_id: 'conversation',
  toolsets: ['core', 'ci_config', 'ci_run'],
  read_only: true,
};

function streamResponse(chunks: Uint8Array[]) {
  return new Response(
    new ReadableStream<Uint8Array>({
      start(controller) {
        for (const chunk of chunks) {
          controller.enqueue(chunk);
        }
        controller.close();
      },
    }),
    { headers: { 'Content-Type': 'text/event-stream' } }
  );
}

describe('assistant streaming API', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it('sends tool options and parses fragmented text and tool events', async () => {
    const toolCall = {
      name: 'orbit_get_pipeline_run',
      arguments_json: '{}',
      result_json: '{}',
      is_error: false,
    };
    const events = [
      { type: 'content_delta', delta: '构建' },
      { type: 'tool_call_started', tool_call: { ...toolCall, result_json: '' } },
      { type: 'tool_call_completed', tool_call: toolCall },
      { type: 'content_delta', delta: '已完成' },
      { type: 'complete', message: '构建已完成' },
    ];
    const encoder = new TextEncoder();
    const prefix = ': heartbeat\r\n\r\ndata: {"type":"content_delta","delta":"';
    const bytes = encoder.encode(
      `: heartbeat\r\n\r\n${events.map((event) => `data: ${JSON.stringify(event)}\r\n\r\n`).join('')}`
    );
    const split = encoder.encode(prefix).length + 1;
    const fetchStream = vi
      .fn()
      .mockResolvedValue(streamResponse([bytes.slice(0, split), bytes.slice(split)]));
    vi.stubGlobal('fetch', fetchStream);
    const onEvent = vi.fn();

    await assistantApi.completeTurnStream('project 1', turn, onEvent);

    expect(fetchStream).toHaveBeenCalledWith(
      'https://orbit.example.test/api/assistant/turn/stream?project_id=project%201',
      expect.objectContaining({
        method: 'POST',
        headers: {
          Authorization: 'Bearer test-token',
          'Content-Type': 'application/json',
          Accept: 'text/event-stream',
        },
        body: JSON.stringify(turn),
      })
    );
    expect(onEvent.mock.calls).toEqual(events.map((event) => [expect.objectContaining(event)]));
  });

  it('rejects a stream that ends after a delta without a complete event', async () => {
    const bytes = new TextEncoder().encode('data: {"type":"content_delta","delta":"partial"}\n\n');
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(streamResponse([bytes])));
    const onEvent = vi.fn();

    await expect(assistantApi.completeTurnStream('project', turn, onEvent)).rejects.toMatchObject({
      code: 'contract_mismatch',
    });
    expect(onEvent.mock.calls).toEqual([
      [expect.objectContaining({ type: 'content_delta', delta: 'partial' })],
    ]);
  });

  it('reports an external abort during stream consumption', async () => {
    const controller = new AbortController();
    const bytes = new TextEncoder().encode(
      'data: {"type":"content_delta","delta":"partial"}\n\ndata: {"type":"complete","message":"final"}\n\n'
    );
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(streamResponse([bytes])));
    const onEvent = vi.fn(() => controller.abort());

    await expect(
      assistantApi.completeTurnStream('project', turn, onEvent, controller.signal)
    ).rejects.toMatchObject({ code: 'request_aborted' });
    expect(onEvent).toHaveBeenCalledOnce();
  });

  it('reports the 600-second deadline as a timeout', async () => {
    vi.useFakeTimers();
    vi.stubGlobal(
      'fetch',
      vi.fn(
        (_url, { signal }: RequestInit) =>
          new Promise((_resolve, reject) => {
            signal?.addEventListener('abort', () => reject(signal.reason), { once: true });
          })
      )
    );
    const result = assistantApi.completeTurnStream('project', turn, vi.fn());
    const assertion = expect(result).rejects.toMatchObject({ code: 'request_timeout' });
    await vi.advanceTimersByTimeAsync(600_000);
    await assertion;
  });

  it('preserves assistant error codes from HTTP and stream responses', async () => {
    const encoder = new TextEncoder();
    const fetchStream = vi
      .fn()
      .mockResolvedValueOnce(
        Response.json(
          {
            code: 'assistant_not_configured',
            error: 'Configure a provider',
            requestId: 'http-request',
          },
          { status: 503 }
        )
      )
      .mockResolvedValueOnce(
        streamResponse([
          encoder.encode(
            'data: {"type":"error","message":"Invalid input","code":"validation_failed","request_id":"stream-request"}\n\n'
          ),
        ])
      );
    vi.stubGlobal('fetch', fetchStream);

    await expect(assistantApi.completeTurnStream('project', turn, vi.fn())).rejects.toMatchObject({
      code: 'assistant_not_configured',
      requestId: 'http-request',
    });
    await expect(assistantApi.completeTurnStream('project', turn, vi.fn())).rejects.toMatchObject({
      code: 'validation_failed',
      requestId: 'stream-request',
    });
  });
});
