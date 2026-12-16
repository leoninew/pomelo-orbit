<template>
  <div class="flex h-full min-h-0 flex-col">
    <section class="dialogue-workspace flex min-h-0 flex-1 overflow-hidden">
      <aside
        v-if="!historyCollapsed"
        class="dialogue-history-pane hidden min-h-0 w-64 shrink-0 lg:flex"
      >
        <AssistantHistory
          :conversations="conversations"
          :active-conversation-id="activeConversationId"
          :loading="historyLoading"
          :disabled="pending || deletingConversation"
          :can-delete="canWrite"
          @new="startNewConversation"
          @select="selectConversation"
          @delete="requestDeleteConversation"
        />
      </aside>

      <div class="flex min-h-0 min-w-0 flex-1 flex-col">
        <div
          role="toolbar"
          :aria-label="t('assistant.toolbar')"
          class="dialogue-toolbar flex min-h-13 shrink-0 flex-wrap items-center gap-2 px-4 py-2"
        >
          <button
            type="button"
            class="app-icon-button shrink-0 lg:hidden"
            :aria-label="t('assistant.history')"
            :title="t('assistant.history')"
            @click="mobileHistoryOpen = true"
          >
            <PanelLeft class="size-4" />
          </button>
          <button
            type="button"
            class="app-icon-button hidden shrink-0 lg:inline-flex"
            :aria-label="t('assistant.toggleHistory')"
            :title="t('assistant.toggleHistory')"
            @click="historyCollapsed = !historyCollapsed"
          >
            <PanelLeftClose v-if="!historyCollapsed" class="size-4" />
            <PanelLeft v-else class="size-4" />
          </button>
          <AppTruncatedText
            :text="activeConversationTitle || t('assistant.newConversation')"
            class="min-w-0 flex-1 text-sm font-medium text-foreground"
          />
          <div class="flex flex-wrap items-center gap-3">
            <SelectControl
              :model-value="scope"
              :options="scopeOptions"
              reset-value="all"
              width-class="w-36"
              :aria-label="t('assistant.scope')"
              :disabled="pending || !canWrite"
              @update:model-value="setScope"
            />
            <label class="flex items-center gap-2 text-sm text-foreground">
              <input
                v-model="readOnly"
                type="checkbox"
                role="switch"
                class="app-checkbox"
                :disabled="pending || !canWrite"
              />
              {{ t('assistant.readOnly') }}
            </label>
            <button
              v-if="activeConversation && canWrite"
              type="button"
              class="app-icon-button text-[var(--orbit-signal-danger-ink)] hover:bg-[var(--orbit-signal-danger-soft)] hover:text-[var(--orbit-signal-danger-ink)]"
              :aria-label="t('common.delete')"
              :title="t('common.delete')"
              :disabled="pending || deletingConversation"
              @click="requestDeleteConversation(activeConversation)"
            >
              <Trash2 class="size-4" />
            </button>
          </div>
        </div>

        <div ref="scrollContainer" class="min-h-0 flex-1 overflow-y-auto p-4 sm:p-6">
          <div class="mx-auto flex min-h-full w-full max-w-[78rem] flex-col gap-5">
            <div
              v-if="messages.length === 0"
              class="flex flex-1 flex-col items-center justify-center gap-3 py-8 text-center"
            >
              <div
                class="mb-1 flex size-12 items-center justify-center rounded-lg bg-[var(--workspace-brand-soft)] text-[var(--workspace-brand-ink)]"
                aria-hidden="true"
              >
                <MessageSquareText class="size-6" />
              </div>
              <h1 class="text-base font-medium text-foreground">
                {{ t('assistant.emptyTitle') }}
              </h1>
              <p class="text-sm text-muted-foreground">{{ t('assistant.empty') }}</p>
            </div>

            <article
              v-for="(item, index) in visibleMessages"
              :key="`${item.role}-${index}`"
              class="flex min-w-0 flex-col gap-1"
              :class="item.role === 'user' ? 'items-end' : 'items-start'"
            >
              <div
                class="dialogue-message min-w-0 break-words rounded-lg px-4 py-3 text-sm leading-6 sm:px-5 sm:py-4"
                :class="
                  item.role === 'user'
                    ? 'dialogue-message-user max-w-[88%] text-foreground sm:max-w-[76%]'
                    : messageClass(item)
                "
              >
                <p v-if="item.role === 'user'" class="whitespace-pre-wrap">{{ item.content }}</p>
                <MarkdownContent v-else-if="item.content" :content="item.content" />
                <details
                  v-for="(call, callIndex) in item.tool_calls"
                  :key="callIndex"
                  class="dialogue-tool-call mt-3 border-t pt-2 text-sm"
                >
                  <summary class="cursor-pointer break-all text-sm text-muted-foreground">
                    {{ call.name }}
                    <span v-if="call.is_error" class="ml-2 text-[var(--orbit-signal-danger-ink)]">
                      {{ t('assistant.toolError') }}
                    </span>
                  </summary>
                  <p class="mt-2 text-sm text-muted-foreground">
                    {{ t('assistant.toolArguments') }}
                  </p>
                  <pre
                    class="app-code-content mt-1 max-h-48 overflow-auto whitespace-pre-wrap break-all rounded-md border border-border bg-muted/50 p-2 text-foreground"
                    >{{ call.arguments_json }}</pre>
                  <p class="mt-2 text-sm text-muted-foreground">{{ t('assistant.toolResult') }}</p>
                  <pre
                    class="app-code-content mt-2 max-h-48 overflow-auto whitespace-pre-wrap break-all rounded-md border border-border bg-muted/50 p-2 text-foreground"
                    >{{ call.result_json }}</pre>
                </details>
              </div>
              <AssistantMessageFooter
                v-if="item !== streamingMessage && item.content"
                :content="item.content"
                :created-at="item.created_at"
              />
            </article>

            <div v-if="pending" class="flex justify-start">
              <div
                class="dialogue-notice min-w-0 rounded-lg px-4 py-3 text-sm text-muted-foreground"
              >
                <span class="processing-status inline-flex items-center gap-2" role="status">
                  <span
                    class="app-status-dot bg-[var(--orbit-signal-info)] animate-pulse motion-reduce:animate-none"
                    aria-hidden="true"
                  />
                  {{ t('assistant.thinking') }}
                </span>
                <ul
                  v-if="toolActivity.length > 0"
                  class="dialogue-tool-call mt-2 space-y-1 border-t pt-2 text-sm"
                >
                  <li
                    v-for="(activity, index) in toolActivity"
                    :key="`${activity.name}-${index}`"
                    :class="
                      activity.status === 'failed' ? 'text-[var(--orbit-signal-danger-ink)]' : ''
                    "
                  >
                    {{ toolActivityText(activity) }}
                  </li>
                </ul>
              </div>
            </div>
          </div>
        </div>

        <form
          v-if="canWrite"
          class="shrink-0 px-4 pb-4 pt-2 sm:px-6 sm:pb-5"
          @submit.prevent="send"
        >
          <div class="dialogue-composer mx-auto w-full max-w-[78rem] rounded-lg p-3">
            <AppTextarea
              v-model="draft"
              class="dialogue-composer-input data-[disabled]:opacity-60"
              :placeholder="t('assistant.placeholder')"
              :aria-label="t('assistant.placeholder')"
              :aria-describedby="composerHintId"
              :disabled="pending || historyLoading || deletingConversation"
              rows="2"
              @keydown.enter.exact.prevent="send"
            />
            <div class="mt-3 flex flex-wrap items-center justify-between gap-3">
              <p :id="composerHintId" class="px-1 text-sm text-muted-foreground">
                {{ t('assistant.inputHint') }}
              </p>
              <button
                v-if="pending"
                class="app-button ml-auto h-9 shrink-0 px-3"
                type="button"
                @click="stopGeneration"
              >
                <Square class="size-4" aria-hidden="true" />
                {{ t('assistant.stop') }}
              </button>
              <button
                v-else
                class="app-button-primary ml-auto h-9 shrink-0 px-3"
                type="submit"
                :disabled="historyLoading || deletingConversation || !draft.trim()"
              >
                <Send class="size-4" aria-hidden="true" />
                {{ t('assistant.send') }}
              </button>
            </div>
          </div>
        </form>
      </div>
    </section>

    <AppDrawer
      v-model:open="mobileHistoryOpen"
      :title="t('assistant.history')"
      body-class="min-h-0 flex-1 overflow-hidden p-0"
    >
      <template #actions>
        <button
          type="button"
          class="app-icon-button"
          :aria-label="t('assistant.newConversation')"
          :title="t('assistant.newConversation')"
          :disabled="pending || deletingConversation"
          @click="startNewConversation"
        >
          <Plus class="size-4" />
        </button>
      </template>
      <AssistantHistory
        :conversations="conversations"
        :active-conversation-id="activeConversationId"
        :loading="historyLoading"
        :disabled="pending || deletingConversation"
        :can-delete="canWrite"
        :show-header="false"
        @new="startNewConversation"
        @select="selectConversation"
        @delete="requestDeleteConversation"
      />
    </AppDrawer>

    <AppDialog
      v-model:open="deleteDialogOpen"
      :title="t('assistant.deleteTitle')"
      width-class="w-[min(420px,calc(100vw-32px))]"
    >
      <p class="text-sm text-foreground">
        {{ t('assistant.deleteDescription') }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="deletingConversation"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="deleteDialogOpen = false"
          @confirm="deleteConversation"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import { storeToRefs } from 'pinia';
  import { computed, nextTick, onUnmounted, ref, shallowRef, useId, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import {
    MessageSquareText,
    PanelLeft,
    PanelLeftClose,
    Plus,
    Send,
    Square,
    Trash2,
  } from '@lucide/vue';
  import { assistantApi } from '@/api/assistant/assistant';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppDrawer from '@/components/ui/AppDrawer.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import MarkdownContent from '@/components/ui/MarkdownContent.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type {
    AssistantConversation,
    AssistantToolCall,
  } from '@/gen/proto/orbit/v1/assistant/assistant';
  import { type AssistantConversationMessage, useAssistantStore } from '@/stores/assistant';
  import { useAuthStore } from '@/stores/auth';
  import { useProjectStore } from '@/stores/project';
  import { ApiError } from '@/utils/request';
  import { nowUTC } from '@/utils/time';
  import { newAssistantConversationId } from './assistantConversationId';
  import {
    asAssistantScope,
    parseAssistantQuery,
    toolsetsForScope,
    type AssistantScope,
  } from './assistantScope';
  import AssistantHistory from './components/AssistantHistory.vue';
  import AssistantMessageFooter from './components/AssistantMessageFooter.vue';

  type ToolActivity = {
    name: string;
    status: 'running' | 'completed' | 'failed';
  };

  const { t } = useI18n();
  const composerHintId = useId();
  const toast = useToast();
  const route = useRoute();
  const router = useRouter();
  const assistantStore = useAssistantStore();
  const authStore = useAuthStore();
  const projectStore = useProjectStore();
  const { activeConversationId, conversations, messages } = storeToRefs(assistantStore);
  const canWrite = computed(() => authStore.hasPermission(PERMISSIONS.DIALOGUE_WRITE));
  const draft = ref('');
  const scope = ref<AssistantScope>('all');
  const readOnly = ref(false);
  const scopeOptions = computed(() => [
    { value: 'all', label: t('assistant.scopeAll') },
    { value: 'ci', label: t('assistant.scopeCI') },
    { value: 'cd', label: t('assistant.scopeCD') },
  ]);
  const turn = shallowRef<AbortController>();
  const pending = computed(() => turn.value !== undefined);
  const streamingMessage = ref<AssistantConversationMessage>();
  const visibleMessages = computed(() =>
    streamingMessage.value?.content ? [...messages.value, streamingMessage.value] : messages.value
  );
  const listLoading = ref(false);
  const detailLoading = ref(false);
  const historyLoading = computed(() => listLoading.value || detailLoading.value);
  const historyCollapsed = ref(false);
  const mobileHistoryOpen = ref(false);
  const deleteDialogOpen = ref(false);
  const deletingConversation = ref(false);
  const conversationToDelete = ref<AssistantConversation>();
  const scrollContainer = ref<HTMLElement>();
  const toolActivity = ref<ToolActivity[]>([]);
  let historyRequest = 0;
  let historySelectionRequest = 0;
  let historyReloadRequest = 0;

  const activeConversation = computed(() =>
    conversations.value.find((conversation) => conversation.id === activeConversationId.value)
  );
  const activeConversationTitle = computed(() => activeConversation.value?.title);

  watch(
    () => projectStore.activeProjectId,
    (projectId, previousProjectId) => {
      cancelActiveTurn();
      if (previousProjectId) {
        draft.value = '';
      }
      deleteDialogOpen.value = false;
      conversationToDelete.value = undefined;
      void loadConversations(projectId);
    },
    { immediate: true }
  );

  watch(
    [() => route.query, pending, deletingConversation],
    ([query, isPending, isDeleting]) => {
      if (
        route.name !== 'Assistant' ||
        isPending ||
        isDeleting ||
        Object.keys(query).length === 0
      ) {
        return;
      }
      const options = parseAssistantQuery(query);
      scope.value = options.scope ?? scope.value;
      if (query.readonly !== undefined || options.prompt) {
        readOnly.value = options.readOnly;
      }
      if (options.prompt) {
        startNewConversation();
        draft.value = options.prompt;
      }
      void router.replace({ path: '/assistant' });
    },
    { immediate: true }
  );

  function setScope(value: unknown) {
    const selected = asAssistantScope(value);
    if (selected) {
      scope.value = selected;
    }
  }

  async function loadConversations(projectId = projectStore.activeProjectId) {
    const requestId = ++historyRequest;
    const selectionAtStart = ++historySelectionRequest;
    ++historyReloadRequest;
    assistantStore.resetConversation();
    conversations.value = [];
    detailLoading.value = false;
    listLoading.value = Boolean(projectId);
    if (!projectId) {
      return;
    }
    try {
      const response = await assistantApi.listConversations(projectId);
      if (requestId !== historyRequest) {
        return;
      }
      conversations.value = response.items;
      if (
        response.items[0] &&
        historySelectionRequest === selectionAtStart &&
        !draft.value.trim()
      ) {
        await selectConversation(response.items[0].id);
      }
    } catch (error: unknown) {
      if (requestId === historyRequest) {
        toast.error(assistantErrorMessage(error));
      }
    } finally {
      if (requestId === historyRequest) {
        listLoading.value = false;
      }
    }
  }

  async function selectConversation(conversationId: string) {
    if (pending.value || conversationId === activeConversationId.value) {
      mobileHistoryOpen.value = false;
      return;
    }
    const requestId = ++historySelectionRequest;
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    detailLoading.value = true;
    try {
      const detail = await assistantApi.getConversation(projectId, conversationId);
      if (requestId !== historySelectionRequest || projectId !== projectStore.activeProjectId) {
        return;
      }
      activeConversationId.value = detail.conversation?.id;
      messages.value = detail.messages;
      draft.value = '';
      mobileHistoryOpen.value = false;
      await scrollToLatest();
    } catch (error: unknown) {
      if (requestId === historySelectionRequest) {
        toast.error(assistantErrorMessage(error));
      }
    } finally {
      if (requestId === historySelectionRequest) {
        detailLoading.value = false;
      }
    }
  }

  function startNewConversation() {
    if (pending.value) {
      return;
    }
    ++historySelectionRequest;
    detailLoading.value = false;
    assistantStore.resetConversation();
    draft.value = '';
    mobileHistoryOpen.value = false;
  }

  function requestDeleteConversation(conversation: AssistantConversation) {
    if (!canWrite.value || pending.value || deletingConversation.value) {
      return;
    }
    conversationToDelete.value = conversation;
    deleteDialogOpen.value = true;
    mobileHistoryOpen.value = false;
  }

  async function deleteConversation() {
    const conversation = conversationToDelete.value;
    const projectId = projectStore.activeProjectId;
    if (
      !canWrite.value ||
      !conversation ||
      conversation.project_id !== projectId ||
      deletingConversation.value ||
      pending.value
    ) {
      return;
    }
    deletingConversation.value = true;
    const requestId = historyRequest;
    ++historyReloadRequest;
    try {
      await assistantApi.deleteConversation(projectId, conversation.id);
      if (requestId !== historyRequest) {
        return;
      }
      conversations.value = conversations.value.filter((item) => item.id !== conversation.id);
      deleteDialogOpen.value = false;
      conversationToDelete.value = undefined;
      if (activeConversationId.value === conversation.id) {
        const nextConversation = conversations.value[0];
        assistantStore.resetConversation();
        if (nextConversation) {
          await selectConversation(nextConversation.id);
        }
      }
      toast.success(t('assistant.deleteSuccess'));
    } catch (error: unknown) {
      if (requestId === historyRequest) {
        toast.error(assistantErrorMessage(error));
      }
    } finally {
      deletingConversation.value = false;
    }
  }

  async function send() {
    const content = draft.value.trim();
    const projectId = projectStore.activeProjectId;
    if (
      !canWrite.value ||
      !content ||
      pending.value ||
      historyLoading.value ||
      deletingConversation.value
    ) {
      return;
    }
    if (!projectId) {
      toast.error(t('assistant.selectProjectRequired'));
      return;
    }

    const conversationId = activeConversationId.value ?? newAssistantConversationId();
    const userMessage = { role: 'user', content, created_at: nowUTC(), tool_calls: [] };
    const userIndex = messages.value.push(userMessage) - 1;
    draft.value = '';
    const controller = new AbortController();
    const isCurrent = () => turn.value === controller && projectId === projectStore.activeProjectId;
    turn.value = controller;
    const responseMessage = ref<AssistantConversationMessage>({
      role: 'assistant',
      content: '',
      tool_calls: [],
    });
    streamingMessage.value = responseMessage.value;
    toolActivity.value = [];
    void scrollToLatest();
    let replaceStreamingContent = false;
    try {
      await assistantApi.completeTurnStream(
        projectId,
        {
          conversation_id: conversationId,
          messages: messages.value
            .filter((message) => !message.interrupted && message.content.trim())
            .map(({ role, content: messageContent }) => ({
              role,
              content: messageContent,
              tool_calls: [],
            })),
          toolsets: toolsetsForScope(scope.value),
          read_only: readOnly.value,
        },
        (event) => {
          if (!isCurrent() || controller.signal.aborted) {
            return;
          }
          if (event.type === 'content_delta') {
            if (replaceStreamingContent) {
              responseMessage.value.content = event.delta;
              replaceStreamingContent = false;
            } else {
              responseMessage.value.content += event.delta;
            }
          } else if (event.type === 'tool_call_started') {
            replaceStreamingContent = true;
            addToolActivity(event.tool_call);
          } else if (event.type === 'tool_call_completed' && event.tool_call) {
            completeToolActivity(event.tool_call);
            responseMessage.value.tool_calls.push(event.tool_call);
          } else if (event.type === 'complete') {
            responseMessage.value.content = event.message;
          }
          void scrollToLatest();
        },
        controller.signal
      );
      if (isCurrent()) {
        activeConversationId.value = conversationId;
        messages.value.push({ ...responseMessage.value, created_at: nowUTC() });
        void refreshConversationList(projectId);
      }
    } catch (error: unknown) {
      if (isCurrent()) {
        messages.value[userIndex] = { ...userMessage, interrupted: true };
        if (responseMessage.value.content || responseMessage.value.tool_calls.length) {
          messages.value.push({
            ...responseMessage.value,
            interrupted: true,
            created_at: nowUTC(),
          });
        }
        if (error instanceof ApiError && error.code === 'request_aborted') {
          toast.info(t('assistant.stopped'));
        } else {
          toast.error(assistantErrorMessage(error));
        }
      }
    } finally {
      if (isCurrent()) {
        turn.value = undefined;
        streamingMessage.value = undefined;
        toolActivity.value = [];
        void scrollToLatest();
      }
    }
  }

  async function refreshConversationList(projectId: string) {
    const requestId = ++historyReloadRequest;
    try {
      const response = await assistantApi.listConversations(projectId);
      if (requestId === historyReloadRequest && projectId === projectStore.activeProjectId) {
        conversations.value = response.items;
      }
    } catch (error: unknown) {
      if (requestId === historyReloadRequest && projectId === projectStore.activeProjectId) {
        toast.error(assistantErrorMessage(error));
      }
    }
  }

  function stopGeneration() {
    turn.value?.abort();
  }

  function cancelActiveTurn() {
    stopGeneration();
    turn.value = undefined;
    streamingMessage.value = undefined;
    toolActivity.value = [];
  }

  function messageClass(message: AssistantConversationMessage) {
    return message.interrupted
      ? 'dialogue-message-interrupted w-full text-foreground'
      : 'dialogue-message-assistant w-full text-foreground';
  }

  function addToolActivity(toolCall: AssistantToolCall | undefined) {
    if (toolCall) {
      toolActivity.value.push({ name: toolCall.name, status: 'running' });
    }
  }

  function completeToolActivity(toolCall: AssistantToolCall) {
    const activity = [...toolActivity.value]
      .reverse()
      .find((item) => item.name === toolCall.name && item.status === 'running');
    if (activity) {
      activity.status = toolCall.is_error ? 'failed' : 'completed';
    }
  }

  function toolActivityText(activity: ToolActivity) {
    if (activity.status === 'failed') {
      return t('assistant.toolFailed', { name: activity.name });
    }
    if (activity.status === 'completed') {
      return t('assistant.toolCompleted', { name: activity.name });
    }
    return t('assistant.toolRunning', { name: activity.name });
  }

  function assistantErrorMessage(error: unknown) {
    if (error instanceof ApiError) {
      if (error.code === 'assistant_not_configured') {
        return t('assistant.notConfigured');
      }
      if (error.code === 'request_timeout') {
        return t('assistant.requestTimeout');
      }
      if (error.code === 'validation_failed') {
        return t('assistant.invalidRequest');
      }
      return error.message;
    }
    return error instanceof Error ? error.message : t('assistant.sendFailed');
  }

  async function scrollToLatest() {
    await nextTick();
    if (scrollContainer.value) {
      scrollContainer.value.scrollTop = scrollContainer.value.scrollHeight;
    }
  }

  onUnmounted(() => {
    cancelActiveTurn();
    ++historyRequest;
    ++historySelectionRequest;
    ++historyReloadRequest;
  });
</script>

<style scoped>
  .dialogue-message,
  .dialogue-notice {
    border: 1px solid var(--dialogue-border);
    background: var(--dialogue-surface);
  }

  .dialogue-message-user {
    border-color: var(--dialogue-accent-border);
    background: var(--dialogue-accent-surface);
  }

  .dialogue-message-interrupted {
    border-style: dashed;
    border-color: var(--orbit-signal-warning-border);
  }

  .dialogue-notice {
    border-color: var(--dialogue-accent-border);
  }

  .dialogue-tool-call {
    border-color: var(--dialogue-border);
  }

  .dialogue-composer {
    border: 1px solid hsl(var(--input));
    background: hsl(var(--card));
    transition:
      border-color 150ms,
      box-shadow 150ms;
  }

  .dialogue-composer:hover {
    border-color: hsl(var(--muted-foreground) / 0.5);
  }

  .dialogue-composer:focus-within {
    border-color: hsl(var(--ring));
    box-shadow: 0 0 0 2px hsl(var(--ring) / 0.2);
  }

  .dialogue-composer-input {
    min-height: 0;
    resize: none;
    border: 0;
    background: transparent;
    padding: 0.25rem;
  }

  .dialogue-composer-input:hover,
  .dialogue-composer-input:focus-within {
    background: transparent;
    box-shadow: none;
  }

  .dialogue-composer-input :deep(.app-textarea-element) {
    field-sizing: content;
    height: auto;
    min-height: 2.75rem;
    max-height: min(12.375rem, 25dvh);
    overflow-y: auto;
  }

  @media (prefers-reduced-motion: reduce) {
    .dialogue-composer {
      transition: none;
    }
  }
</style>
