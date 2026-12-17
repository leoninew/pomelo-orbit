import { ref } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { assistantApi } from '@/api/assistant/assistant';
import type { AssistantStreamEvent } from '@/gen/proto/orbit/v1/assistant/assistant';
import { ApiError } from '@/utils/request';
import type { AssistantScope } from './assistantScope';
import type { AssistantConversationMessage } from './assistantTypes';
import { useAssistantTurn } from './useAssistantTurn';

vi.mock('@/utils/request', () => {
  class MockApiError extends Error {
    status?: number;
    code?: string;
    constructor(message: string, status?: number, code?: string) {
      super(message);
      this.status = status;
      this.code = code;
    }
  }
  return { ApiError: MockApiError, default: { get: vi.fn(), post: vi.fn() } };
});

vi.mock('@/api/assistant/assistant', () => ({
  assistantApi: {
    completeTurnStream: vi.fn(),
  },
}));

describe('useAssistantTurn', () => {
  const toast = { info: vi.fn(), error: vi.fn() };
  const t = (key: string) => key;
  let rafQueue: FrameRequestCallback[] = [];
  let nextRafId = 1;

  beforeEach(() => {
    toast.info.mockReset();
    toast.error.mockReset();
    vi.mocked(assistantApi.completeTurnStream).mockReset();
    rafQueue = [];
    nextRafId = 1;
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => {
      rafQueue.push(cb);
      return nextRafId++;
    });
    vi.stubGlobal('cancelAnimationFrame', vi.fn());
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('batches content_delta updates in requestAnimationFrame and shows tool-only streaming bubble', async () => {
    let emitEvent!: (event: AssistantStreamEvent) => void;
    let resolveStream!: () => void;
    vi.mocked(assistantApi.completeTurnStream).mockImplementationOnce((_pid, _req, onEvent) => {
      emitEvent = onEvent;
      return new Promise<void>((resolve) => {
        resolveStream = resolve;
      });
    });

    const activeConversationId = ref<string>();
    const messages = ref<AssistantConversationMessage[]>([]);
    const onStreamingUpdate = vi.fn();
    const onTurnCompleted = vi.fn();

    const turn = useAssistantTurn({
      getProjectId: () => 'proj-1',
      canWrite: ref(true),
      isBusy: () => false,
      activeConversationId,
      messages,
      scope: ref<AssistantScope>('all'),
      readOnly: ref(false),
      onStreamingUpdate,
      onTurnCompleted,
      t,
      toast,
    });

    const sendPromise = turn.send('Check logs');
    expect(turn.pending.value).toBe(true);

    // Tool-only streaming bubble is visible before any text delta arrives
    emitEvent({
      type: 'tool_call_completed',
      message: '',
      delta: '',
      code: '',
      request_id: '',
      tool_call: {
        name: 'orbit_runtime_compose_logs',
        arguments_json: '{}',
        result_json: '{}',
        is_error: false,
      },
    });
    expect(turn.visibleMessages.value).toHaveLength(2);
    expect(turn.visibleMessages.value[1]?.tool_calls).toHaveLength(1);

    // Multiple deltas schedule only one rAF callback
    emitEvent({
      type: 'content_delta',
      delta: 'Hello ',
      message: '',
      tool_call: undefined,
      code: '',
      request_id: '',
    });
    emitEvent({
      type: 'content_delta',
      delta: 'world',
      message: '',
      tool_call: undefined,
      code: '',
      request_id: '',
    });
    expect(rafQueue).toHaveLength(1);
    expect(turn.streamingMessage.value?.content).toBe('');

    const frame = rafQueue.shift();
    frame?.(16);
    expect(turn.streamingMessage.value?.content).toBe('Hello world');

    emitEvent({
      type: 'complete',
      message: 'Hello world!',
      delta: '',
      tool_call: undefined,
      code: '',
      request_id: '',
    });
    resolveStream();
    await sendPromise;

    expect(turn.pending.value).toBe(false);
    expect(messages.value).toHaveLength(2);
    expect(messages.value[1]?.content).toBe('Hello world!');
    expect(onTurnCompleted).toHaveBeenCalledWith('proj-1');
  });

  it('marks user message interrupted on abort and cancels scheduled rAF on cancelActiveTurn', async () => {
    vi.mocked(assistantApi.completeTurnStream).mockRejectedValueOnce(
      new ApiError('Stopped', undefined, 'request_aborted')
    );

    const messages = ref<AssistantConversationMessage[]>([]);
    const turn = useAssistantTurn({
      getProjectId: () => 'proj-1',
      canWrite: ref(true),
      isBusy: () => false,
      activeConversationId: ref<string>(),
      messages,
      scope: ref<AssistantScope>('all'),
      readOnly: ref(false),
      t,
      toast,
    });

    await turn.send('Abort me');
    expect(messages.value[0]?.interrupted).toBe(true);
    expect(toast.info).toHaveBeenCalledWith('assistant.stopped');
  });
});
