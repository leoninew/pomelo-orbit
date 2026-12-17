<template>
  <nav
    class="dialogue-history flex h-full min-h-0 min-w-0 flex-1 flex-col"
    :aria-label="t('assistant.history')"
  >
    <div
      v-if="showHeader"
      class="dialogue-history-header flex min-h-13 shrink-0 items-center justify-between px-3 py-2"
    >
      <span class="text-sm font-medium text-foreground">{{ t('assistant.history') }}</span>
      <button
        v-if="canWrite"
        type="button"
        class="app-icon-button"
        :aria-label="t('assistant.newConversation')"
        :title="t('assistant.newConversation')"
        :disabled="disabled"
        @click="emit('new')"
      >
        <Plus class="size-4" />
      </button>
    </div>

    <div v-if="loading" class="flex flex-1 items-center justify-center">
      <AppSpinner class="size-5" />
    </div>
    <div v-else-if="error" class="space-y-3 px-4 py-5">
      <p class="text-sm leading-6 text-destructive" role="alert">{{ error }}</p>
      <button type="button" class="app-button" :disabled="disabled" @click="emit('retry')">
        {{ t('common.retry') }}
      </button>
    </div>
    <p
      v-else-if="conversations.length === 0"
      class="px-4 py-5 text-sm leading-6 text-muted-foreground"
    >
      {{ t('assistant.historyEmpty') }}
    </p>
    <ol v-else class="min-h-0 flex-1 space-y-1 overflow-y-auto p-2">
      <li
        v-for="conversation in conversations"
        :key="conversation.id"
        class="dialogue-history-item flex min-w-0 items-center rounded-md transition-colors"
        :data-active="conversation.id === activeConversationId ? '' : undefined"
      >
        <button
          type="button"
          class="min-w-0 flex-1 rounded-md px-3 py-2 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
          :aria-current="conversation.id === activeConversationId ? 'true' : undefined"
          :disabled="disabled"
          @click="emit('select', conversation.id)"
        >
          <AppTruncatedText :text="conversation.title" as-child>
            <span class="dialogue-history-title">{{ conversation.title }}</span>
          </AppTruncatedText>
          <span class="mt-0.5 block text-sm text-muted-foreground">
            {{ formatRelativeTime(conversation.updated_at) }}
          </span>
        </button>
        <AppActionMenu
          v-if="canWrite && !disabled"
          :options="conversationActions"
          @select="handleConversationAction($event, conversation)"
        >
          <template #trigger>
            <button
              type="button"
              class="app-icon-button mr-1 shrink-0"
              :aria-label="t('assistant.conversationActions')"
              :title="t('assistant.conversationActions')"
            >
              <Ellipsis class="size-4" />
            </button>
          </template>
        </AppActionMenu>
      </li>
    </ol>
  </nav>
</template>

<script setup lang="ts">
  import { Ellipsis, Plus } from '@lucide/vue';
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppActionMenu from '@/components/ui/AppActionMenu.vue';
  import AppSpinner from '@/components/ui/AppSpinner.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import type { AssistantConversation } from '@/gen/proto/orbit/v1/assistant/assistant';
  import { formatRelativeTime } from '@/utils/time';

  withDefaults(
    defineProps<{
      conversations: AssistantConversation[];
      activeConversationId?: string;
      loading: boolean;
      error?: string;
      showHeader?: boolean;
      disabled?: boolean;
      canWrite: boolean;
    }>(),
    { showHeader: true, error: '' }
  );

  const emit = defineEmits<{
    new: [];
    select: [conversationId: string];
    delete: [conversation: AssistantConversation];
    retry: [];
  }>();

  const { t } = useI18n();
  const conversationActions = computed(() => [
    { value: 'delete', label: t('common.delete'), destructive: true },
  ]);

  function handleConversationAction(action: string, conversation: AssistantConversation) {
    if (action === 'delete') {
      emit('delete', conversation);
    }
  }
</script>
