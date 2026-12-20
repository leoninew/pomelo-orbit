import { computed, ref, type Ref } from 'vue';
import { assistantApi } from '@/api/assistant/assistant';
import type { AssistantConversation } from '@/gen/proto/orbit/v1/assistant/assistant';
import { isAbortError } from '@/utils/api-error';
import {
  attachMessageIds,
  formatAssistantError,
  type AssistantConversationMessage,
} from './assistantTypes';

export interface UseAssistantConversationsOptions {
  getProjectId: () => string | null;
  canWrite: Ref<boolean>;
  isPending: () => boolean;
  shouldAutoSelect: () => boolean;
  onConversationSelected?: () => void;
  onNewConversation?: () => void;
  t: (key: string) => string;
  toast: {
    success: (message: string) => void;
    error: (message: string) => void;
  };
}

export function useAssistantConversations(options: UseAssistantConversationsOptions) {
  const conversations = ref<AssistantConversation[]>([]);
  const activeConversationId = ref<string>();
  const messages = ref<AssistantConversationMessage[]>([]);
  const listLoading = ref(false);
  const listError = ref('');
  const detailLoading = ref(false);
  const deleteDialogOpen = ref(false);
  const deletingConversation = ref(false);
  const conversationToDelete = ref<AssistantConversation>();
  const deleteSubmitError = ref('');

  let active = true;
  let listSeq = 0;
  let selectionSeq = 0;
  let reloadSeq = 0;
  let deleteSeq = 0;
  let listAbort: AbortController | undefined;
  let detailAbort: AbortController | undefined;
  let reloadAbort: AbortController | undefined;
  let deleteAbort: AbortController | undefined;

  const activeConversation = computed(() =>
    conversations.value.find((conversation) => conversation.id === activeConversationId.value)
  );
  const activeConversationTitle = computed(() => activeConversation.value?.title);

  function abortController(controller?: AbortController) {
    controller?.abort();
  }

  function resetDeleteDialogState() {
    abortController(deleteAbort);
    deleteAbort = undefined;
    deleteSeq += 1;
    deleteDialogOpen.value = false;
    deletingConversation.value = false;
    conversationToDelete.value = undefined;
    deleteSubmitError.value = '';
  }

  function resetActiveConversation() {
    activeConversationId.value = undefined;
    messages.value = [];
  }

  async function loadConversations(projectId: string | null = options.getProjectId()) {
    abortController(listAbort);
    abortController(detailAbort);
    abortController(reloadAbort);
    listAbort = undefined;
    detailAbort = undefined;
    reloadAbort = undefined;
    resetDeleteDialogState();

    const requestSeq = ++listSeq;
    const selectionAtStart = ++selectionSeq;
    reloadSeq += 1;

    resetActiveConversation();
    conversations.value = [];
    listError.value = '';
    detailLoading.value = false;
    listLoading.value = Boolean(projectId);

    if (!projectId) {
      return;
    }

    const controller = new AbortController();
    listAbort = controller;

    try {
      const response = await assistantApi.listConversations(projectId, controller.signal);
      if (!active || requestSeq !== listSeq || projectId !== options.getProjectId()) {
        return;
      }
      conversations.value = response.items;
      listLoading.value = false;
      if (response.items[0] && selectionSeq === selectionAtStart && options.shouldAutoSelect()) {
        void selectConversation(response.items[0].id);
      }
    } catch (error: unknown) {
      if (
        !active ||
        requestSeq !== listSeq ||
        projectId !== options.getProjectId() ||
        isAbortError(error)
      ) {
        return;
      }
      listError.value = formatAssistantError(error, options.t, 'assistant.historyLoadFailed');
      listLoading.value = false;
    } finally {
      if (listAbort === controller) {
        listAbort = undefined;
      }
      if (active && requestSeq === listSeq) {
        listLoading.value = false;
      }
    }
  }

  async function selectConversation(conversationId: string) {
    if (options.isPending() || conversationId === activeConversationId.value) {
      options.onConversationSelected?.();
      return;
    }
    const projectId = options.getProjectId();
    if (!projectId) {
      return;
    }

    abortController(detailAbort);
    const controller = new AbortController();
    detailAbort = controller;
    const requestSeq = ++selectionSeq;
    detailLoading.value = true;

    try {
      const detail = await assistantApi.getConversation(
        projectId,
        conversationId,
        controller.signal
      );
      if (!active || requestSeq !== selectionSeq || projectId !== options.getProjectId()) {
        return;
      }
      const resolvedId = detail.conversation?.id ?? conversationId;
      activeConversationId.value = resolvedId;
      messages.value = attachMessageIds(resolvedId, detail.messages);
      options.onConversationSelected?.();
    } catch (error: unknown) {
      if (
        !active ||
        requestSeq !== selectionSeq ||
        projectId !== options.getProjectId() ||
        isAbortError(error)
      ) {
        return;
      }
      options.toast.error(formatAssistantError(error, options.t));
    } finally {
      if (detailAbort === controller) {
        detailAbort = undefined;
      }
      if (active && requestSeq === selectionSeq) {
        detailLoading.value = false;
      }
    }
  }

  function startNewConversation() {
    if (!options.canWrite.value || options.isPending()) {
      return;
    }
    abortController(detailAbort);
    detailAbort = undefined;
    selectionSeq += 1;
    detailLoading.value = false;
    resetActiveConversation();
    options.onNewConversation?.();
  }

  function requestDeleteConversation(conversation: AssistantConversation) {
    if (!options.canWrite.value || options.isPending() || deletingConversation.value) {
      return;
    }
    conversationToDelete.value = conversation;
    deleteSubmitError.value = '';
    deleteDialogOpen.value = true;
  }

  function handleDeleteDialogOpenChange(open: boolean) {
    if (!open && deletingConversation.value) {
      return;
    }
    deleteDialogOpen.value = open;
    if (!open) {
      conversationToDelete.value = undefined;
      deleteSubmitError.value = '';
    }
  }

  async function deleteConversation() {
    const conversation = conversationToDelete.value;
    const projectId = options.getProjectId();
    if (
      !options.canWrite.value ||
      !conversation ||
      !projectId ||
      conversation.project_id !== projectId ||
      deletingConversation.value ||
      options.isPending()
    ) {
      return;
    }

    abortController(deleteAbort);
    const controller = new AbortController();
    deleteAbort = controller;
    const currentDeleteSeq = ++deleteSeq;
    const listSeqSnapshot = listSeq;
    reloadSeq += 1;
    deletingConversation.value = true;
    deleteSubmitError.value = '';

    try {
      await assistantApi.deleteConversation(projectId, conversation.id, controller.signal);
      if (
        !active ||
        currentDeleteSeq !== deleteSeq ||
        listSeqSnapshot !== listSeq ||
        projectId !== options.getProjectId()
      ) {
        return;
      }
      conversations.value = conversations.value.filter((item) => item.id !== conversation.id);
      deleteDialogOpen.value = false;
      conversationToDelete.value = undefined;
      deleteSubmitError.value = '';
      if (activeConversationId.value === conversation.id) {
        const nextConversation = conversations.value[0];
        resetActiveConversation();
        if (nextConversation) {
          void selectConversation(nextConversation.id);
        }
      }
      options.toast.success(options.t('assistant.deleteSuccess'));
    } catch (error: unknown) {
      if (
        !active ||
        currentDeleteSeq !== deleteSeq ||
        listSeqSnapshot !== listSeq ||
        projectId !== options.getProjectId() ||
        isAbortError(error)
      ) {
        return;
      }
      deleteSubmitError.value = formatAssistantError(error, options.t, 'assistant.deleteFailed');
    } finally {
      if (deleteAbort === controller) {
        deleteAbort = undefined;
      }
      if (active && currentDeleteSeq === deleteSeq) {
        deletingConversation.value = false;
      }
    }
  }

  async function refreshConversationList(projectId: string) {
    abortController(reloadAbort);
    const controller = new AbortController();
    reloadAbort = controller;
    const requestSeq = ++reloadSeq;

    try {
      const response = await assistantApi.listConversations(projectId, controller.signal);
      if (!active || requestSeq !== reloadSeq || projectId !== options.getProjectId()) {
        return;
      }
      conversations.value = response.items;
      listError.value = '';
    } catch (error: unknown) {
      if (
        !active ||
        requestSeq !== reloadSeq ||
        projectId !== options.getProjectId() ||
        isAbortError(error)
      ) {
        return;
      }
      options.toast.error(formatAssistantError(error, options.t, 'assistant.historyLoadFailed'));
    } finally {
      if (reloadAbort === controller) {
        reloadAbort = undefined;
      }
    }
  }

  function dispose() {
    active = false;
    abortController(listAbort);
    abortController(detailAbort);
    abortController(reloadAbort);
    abortController(deleteAbort);
    listAbort = undefined;
    detailAbort = undefined;
    reloadAbort = undefined;
    deleteAbort = undefined;
    listSeq += 1;
    selectionSeq += 1;
    reloadSeq += 1;
    deleteSeq += 1;
    deletingConversation.value = false;
    deleteDialogOpen.value = false;
    conversationToDelete.value = undefined;
    deleteSubmitError.value = '';
  }

  return {
    conversations,
    activeConversationId,
    activeConversation,
    activeConversationTitle,
    messages,
    listLoading,
    listError,
    detailLoading,
    deleteDialogOpen,
    deletingConversation,
    conversationToDelete,
    deleteSubmitError,
    loadConversations,
    selectConversation,
    startNewConversation,
    requestDeleteConversation,
    handleDeleteDialogOpenChange,
    deleteConversation,
    refreshConversationList,
    dispose,
  };
}
