import { ref } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { assistantApi } from '@/api/assistant/assistant';
import { ApiError } from '@/utils/api-error';
import type { AssistantScope } from './assistantScope';
import type { AssistantConversationMessage } from './assistantTypes';
import { useAssistantTurn } from './useAssistantTurn';

vi.mock('@/api/assistant/assistant', () => ({
  assistantApi: {
    completeTurnStream: vi.fn(),
  },
}));

describe('useAssistantTurn', () => {
  const toast = { info: vi.fn(), error: vi.fn() };
  const t = (key: string) => key;

  beforeEach(() => {
    toast.info.mockReset();
    toast.error.mockReset();
    vi.mocked(assistantApi.completeTurnStream).mockReset();
  });

  it('marks user message interrupted on abort', async () => {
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
