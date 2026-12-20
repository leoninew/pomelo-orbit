import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { AssistantTurnReq } from '@/gen/proto/orbit/v1/assistant/assistant';
import request from '@/utils/request';
import { assistantApi } from './assistant';

vi.mock('@/config', () => ({ default: { publicUrl: 'https://orbit.example.test' } }));
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ syncToken: () => 'test-token' }) }));
vi.mock('@/utils/handle-unauthorized', () => ({ handleUnauthorized: vi.fn() }));
vi.mock('@/utils/request', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/utils/request')>();
  return {
    ...actual,
    default: {
      get: vi.fn(),
      delete: vi.fn(),
    },
  };
});

const turn: AssistantTurnReq = {
  messages: [{ role: 'user', content: 'Check the build', tool_calls: [] }],
  conversation_id: 'conversation',
  toolsets: ['core', 'ci_config', 'ci_run'],
  read_only: true,
};

function streamResponse(chunks: Uint8Array[], contentType = 'text/event-stream') {
  return new Response(
    new ReadableStream<Uint8Array>({
      start(controller) {
        for (const chunk of chunks) {
          controller.enqueue(chunk);
        }
        controller.close();
      },
    }),
    { headers: { 'Content-Type': contentType } }
  );
}

describe('assistant API', () => {
  beforeEach(() => {
    vi.mocked(request.get).mockReset();
    vi.mocked(request.delete).mockReset();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('forwards project_id, encoded conversation_id, and AbortSignal on CRUD endpoints', async () => {
    const controller = new AbortController();

    await assistantApi.listConversations('proj-1', controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/assistant/conversation', {
      params: { project_id: 'proj-1' },
      signal: controller.signal,
    });

    await assistantApi.getConversation('proj-1', 'conv/1?x', controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/assistant/conversation/conv%2F1%3Fx', {
      params: { project_id: 'proj-1' },
      signal: controller.signal,
    });

    await assistantApi.deleteConversation('proj-1', 'conv/1?x', controller.signal);
    expect(request.delete).toHaveBeenCalledWith('/api/assistant/conversation/conv%2F1%3Fx', {
      params: { project_id: 'proj-1' },
      signal: controller.signal,
    });
  });

  it('sends tool options, accepts case-insensitive content-type, and parses fragmented events', async () => {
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
      .mockResolvedValue(
        streamResponse(
          [bytes.slice(0, split), bytes.slice(split)],
          'TEXT/EVENT-STREAM; charset=utf-8'
        )
      );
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

  it('rejects malformed JSON and malformed tool_call as contract_mismatch', async () => {
    const encoder = new TextEncoder();
    const fetchStream = vi
      .fn()
      .mockResolvedValueOnce(streamResponse([encoder.encode('data: {bad-json\n\n')]))
      .mockResolvedValueOnce(
        streamResponse([
          encoder.encode('data: {"type":"tool_call_started","tool_call":{"name":123}}\n\n'),
        ])
      );
    vi.stubGlobal('fetch', fetchStream);

    for (let i = 0; i < 2; i += 1) {
      await expect(assistantApi.completeTurnStream('project', turn, vi.fn())).rejects.toMatchObject(
        { code: 'contract_mismatch' }
      );
    }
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
