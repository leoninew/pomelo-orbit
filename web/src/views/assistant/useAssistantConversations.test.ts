// @vitest-environment happy-dom
import { ref } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { assistantApi } from '@/api/assistant/assistant';
import type {
  AssistantConversation,
  AssistantConversationDetailResp,
} from '@/gen/proto/orbit/v1/assistant/assistant';
import { useAssistantConversations } from './useAssistantConversations';

vi.mock('@/utils/request', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/utils/request')>();
  class MockApiError extends Error {
    status?: number;
    code?: string;
    constructor(message: string, status?: number, code?: string) {
      super(message);
      this.status = status;
      this.code = code;
    }
  }
  return {
    ...actual,
    ApiError: MockApiError,
    default: { get: vi.fn(), delete: vi.fn() },
  };
});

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

  it('decouples listLoading from detailLoading and lets startNewConversation unlock cleanly', async () => {
    let detailSignal: AbortSignal | undefined;
    let resolveDetail!: (value: AssistantConversationDetailResp) => void;
    vi.mocked(assistantApi.listConversations).mockResolvedValueOnce({
      items: [makeConversation('c1')],
    });
    vi.mocked(assistantApi.getConversation).mockImplementationOnce((_pid, _cid, signal) => {
      detailSignal = signal;
      return new Promise<AssistantConversationDetailResp>((resolve) => {
        resolveDetail = resolve;
      });
    });

    const projectId = ref<string | null>('proj-1');
    const canWrite = ref(true);
    const manager = useAssistantConversations({
      getProjectId: () => projectId.value,
      canWrite,
      isPending: () => false,
      shouldAutoSelect: () => true,
      t,
      toast,
    });

    await manager.loadConversations('proj-1');
    expect(manager.listLoading.value).toBe(false);
    expect(manager.detailLoading.value).toBe(true);

    manager.startNewConversation();
    expect(detailSignal?.aborted).toBe(true);
    expect(manager.detailLoading.value).toBe(false);
    expect(manager.activeConversationId.value).toBeUndefined();

    resolveDetail({ conversation: makeConversation('c1'), messages: [] });
    await Promise.resolve();
    expect(manager.activeConversationId.value).toBeUndefined();
  });

  it('sets listError on list failure and protects delete dialog while busy or switching project', async () => {
    vi.mocked(assistantApi.listConversations)
      .mockRejectedValueOnce(new Error('List unavailable'))
      .mockResolvedValueOnce({ items: [makeConversation('c1'), makeConversation('c2')] })
      .mockResolvedValueOnce({ items: [] });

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

    let resolveDelete!: () => void;
    vi.mocked(assistantApi.deleteConversation).mockReturnValueOnce(
      new Promise<void>((resolve) => {
        resolveDelete = resolve;
      })
    );

    const target = makeConversation('c1');
    manager.requestDeleteConversation(target);
    expect(manager.deleteDialogOpen.value).toBe(true);

    const deletePromise = manager.deleteConversation();
    expect(manager.deletingConversation.value).toBe(true);

    // Busy blocks dialog close
    manager.handleDeleteDialogOpenChange(false);
    expect(manager.deleteDialogOpen.value).toBe(true);

    // Switching project resets deleting state and invalidates stale delete toast
    projectId.value = 'proj-2';
    await manager.loadConversations('proj-2');
    expect(manager.deletingConversation.value).toBe(false);
    expect(manager.deleteDialogOpen.value).toBe(false);

    resolveDelete();
    await deletePromise;
    expect(toast.success).not.toHaveBeenCalled();
  });
});
