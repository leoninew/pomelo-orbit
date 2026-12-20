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
          :loading="listLoading"
          :error="listError"
          :disabled="pending || deletingConversation"
          :can-write="canWrite"
          @new="handleNewConversation"
          @select="handleSelectConversation"
          @delete="handleRequestDelete"
          @retry="loadConversations()"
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
            :aria-expanded="!historyCollapsed"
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
              class="app-icon-button-danger"
              :aria-label="t('common.delete')"
              :title="t('common.delete')"
              :disabled="pending || deletingConversation"
              @click="handleRequestDelete(activeConversation)"
            >
              <Trash2 class="size-4" />
            </button>
          </div>
        </div>

        <AssistantMessageThread
          ref="messageThread"
          :messages="visibleMessages"
          :streaming-message-id="streamingMessage?.id"
          :detail-loading="detailLoading"
          :pending="pending"
          :can-write="canWrite"
          :tool-activity="toolActivity"
        />

        <AssistantComposer
          v-if="canWrite"
          v-model="draft"
          :pending="pending"
          :disabled="listLoading || detailLoading || deletingConversation"
          @send="handleSend"
          @stop="stopGeneration"
        />
      </div>
    </section>

    <AppDrawer
      v-model:open="mobileHistoryOpen"
      :title="t('assistant.history')"
      body-class="min-h-0 flex-1 overflow-hidden p-0"
    >
      <template #actions>
        <button
          v-if="canWrite"
          type="button"
          class="app-icon-button"
          :aria-label="t('assistant.newConversation')"
          :title="t('assistant.newConversation')"
          :disabled="pending || deletingConversation"
          @click="handleNewConversation"
        >
          <Plus class="size-4" />
        </button>
      </template>
      <AssistantHistory
        :conversations="conversations"
        :active-conversation-id="activeConversationId"
        :loading="listLoading"
        :error="listError"
        :disabled="pending || deletingConversation"
        :can-write="canWrite"
        :show-header="false"
        @new="handleNewConversation"
        @select="handleSelectConversation"
        @delete="handleRequestDelete"
        @retry="loadConversations()"
      />
    </AppDrawer>

    <AssistantDeleteDialog
      :open="deleteDialogOpen"
      :conversation-title="conversationToDelete?.title"
      :busy="deletingConversation"
      :submit-error="deleteSubmitError"
      @update:open="handleDeleteDialogOpenChange"
      @confirm="deleteConversation"
    />
  </div>
</template>

<script setup lang="ts">
  import { PanelLeft, PanelLeftClose, Plus, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import AppDrawer from '@/components/ui/AppDrawer.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { AssistantConversation } from '@/gen/proto/orbit/v1/assistant/assistant';
  import { useAuthStore } from '@/stores/auth';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { asAssistantScope, parseAssistantQuery, type AssistantScope } from './assistantScope';
  import AssistantComposer from './components/AssistantComposer.vue';
  import AssistantDeleteDialog from './components/AssistantDeleteDialog.vue';
  import AssistantHistory from './components/AssistantHistory.vue';
  import AssistantMessageThread from './components/AssistantMessageThread.vue';
  import { useAssistantConversations } from './useAssistantConversations';
  import { useAssistantTurn } from './useAssistantTurn';

  const { t } = useI18n();
  const toast = useToast();
  const route = useRoute();
  const router = useRouter();
  const authStore = useAuthStore();
  const projectStore = useProjectStore();

  const canWrite = computed(() => authStore.hasPermission(PERMISSIONS.DIALOGUE_WRITE));
  const draft = ref('');
  const scope = ref<AssistantScope>('all');
  const readOnly = ref(false);
  const scopeOptions = computed(() => [
    { value: 'all', label: t('assistant.scopeAll') },
    { value: 'ci', label: t('assistant.scopeCI') },
    { value: 'cd', label: t('assistant.scopeCD') },
  ]);
  const historyCollapsed = ref(false);
  const mobileHistoryOpen = ref(false);
  const messageThread = ref<InstanceType<typeof AssistantMessageThread>>();

  const {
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
    dispose: disposeConversations,
  } = useAssistantConversations({
    getProjectId: () => projectStore.activeProjectId,
    canWrite,
    isPending: () => pending.value,
    shouldAutoSelect: () => !canWrite.value || !draft.value.trim(),
    onConversationSelected: () => {
      draft.value = '';
      mobileHistoryOpen.value = false;
      void messageThread.value?.scrollToBottom();
    },
    onNewConversation: () => {
      draft.value = '';
      mobileHistoryOpen.value = false;
    },
    t,
    toast,
  });

  const {
    pending,
    streamingMessage,
    visibleMessages,
    toolActivity,
    send,
    stopGeneration,
    cancelActiveTurn,
  } = useAssistantTurn({
    getProjectId: () => projectStore.activeProjectId,
    canWrite,
    isBusy: () => listLoading.value || detailLoading.value || deletingConversation.value,
    activeConversationId,
    messages,
    scope,
    readOnly,
    onUserSent: () => {
      void messageThread.value?.scrollToBottom();
    },
    onStreamingUpdate: () => {
      void messageThread.value?.scrollIfSticky();
    },
    onTurnCompleted: (projectId) => {
      void refreshConversationList(projectId);
    },
    t,
    toast,
  });

  function setScope(value: unknown) {
    const selected = asAssistantScope(value);
    if (selected) {
      scope.value = selected;
    }
  }

  function handleNewConversation() {
    startNewConversation();
  }

  function handleSelectConversation(conversationId: string) {
    void selectConversation(conversationId);
  }

  function handleRequestDelete(conversation: AssistantConversation) {
    requestDeleteConversation(conversation);
    mobileHistoryOpen.value = false;
  }

  function handleSend() {
    void send(draft.value, () => {
      draft.value = '';
    });
  }

  watch(
    () => projectStore.activeProjectId,
    (projectId, previousProjectId) => {
      cancelActiveTurn();
      if (previousProjectId) {
        draft.value = '';
      }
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
      if (options.prompt && canWrite.value) {
        startNewConversation();
        draft.value = options.prompt;
      }
      if (projectStore.activeProjectId) {
        void router.replace({ path: projectPath(projectStore.activeProjectId, '/assistant') });
      }
    },
    { immediate: true }
  );

  onUnmounted(() => {
    cancelActiveTurn();
    disposeConversations();
  });
</script>
