import { ref } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { assistantApi } from '@/api/assistant/assistant';
import type { AssistantConversation } from '@/gen/proto/orbit/v1/assistant/assistant';
import { useAssistantConversations } from './useAssistantConversations';

vi.mock('@/api/assistant/assistant', () => ({
  assistantApi: {
    listConversations: vi.fn(),
    getConversation: vi.fn(),
    deleteConversation: vi.fn(),
  },
}));

function makeConversation(
  id: string,
  projectId = 'proj-1',
  title = `Conv ${id}`
): AssistantConversation {
  return {
    id,
    project_id: projectId,
    title,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  };
}

describe('useAssistantConversations', () => {
  const toast = { success: vi.fn(), error: vi.fn() };
  const t = (key: string) => key;

  beforeEach(() => {
    toast.success.mockReset();
    toast.error.mockReset();
    vi.mocked(assistantApi.listConversations).mockReset();
    vi.mocked(assistantApi.getConversation).mockReset();
    vi.mocked(assistantApi.deleteConversation).mockReset();
  });

  it('sets listError on failure, recovers on retry, and deletes a conversation', async () => {
    vi.mocked(assistantApi.listConversations)
      .mockRejectedValueOnce(new Error('List unavailable'))
      .mockResolvedValueOnce({ items: [makeConversation('c1'), makeConversation('c2')] });
    vi.mocked(assistantApi.deleteConversation).mockResolvedValueOnce();

    const projectId = ref<string | null>('proj-1');
    const canWrite = ref(true);
    const manager = useAssistantConversations({
      getProjectId: () => projectId.value,
      canWrite,
      isPending: () => false,
      shouldAutoSelect: () => false,
      t,
      toast,
    });

    await manager.loadConversations('proj-1');
    expect(manager.listError.value).toBe('List unavailable');
    expect(manager.listLoading.value).toBe(false);

    await manager.loadConversations('proj-1');
    expect(manager.listError.value).toBe('');
    expect(manager.conversations.value).toHaveLength(2);

    manager.requestDeleteConversation(makeConversation('c1'));
    expect(manager.deleteDialogOpen.value).toBe(true);

    await manager.deleteConversation();
    expect(assistantApi.deleteConversation).toHaveBeenCalledWith(
      'proj-1',
      'c1',
      expect.any(AbortSignal)
    );
    expect(manager.deletingConversation.value).toBe(false);
    expect(manager.deleteDialogOpen.value).toBe(false);
    expect(manager.conversations.value.map((item) => item.id)).toEqual(['c2']);
    expect(toast.success).toHaveBeenCalledWith('assistant.deleteSuccess');
  });
});
