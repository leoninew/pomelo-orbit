<template>
  <div
    ref="scrollContainer"
    class="min-h-0 flex-1 overflow-y-auto p-4 sm:p-6"
    @scroll="handleScroll"
  >
    <div class="mx-auto flex min-h-full w-full max-w-[78rem] flex-col gap-5">
      <AppLoadingState v-if="detailLoading" size="section" />
      <div
        v-else-if="messages.length === 0 && !pending"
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
        <p class="text-sm text-muted-foreground">
          {{ canWrite ? t('assistant.empty') : t('assistant.emptyReadOnly') }}
        </p>
      </div>

      <template v-else>
        <article
          v-for="item in messages"
          :key="item.id"
          class="flex min-w-0 flex-col gap-1"
          :class="item.role === 'user' ? 'items-end' : 'items-start'"
        >
          <div
            class="dialogue-message min-w-0 break-words rounded-lg px-4 py-3 text-sm leading-6 sm:px-5 sm:py-4"
            :class="messageClass(item)"
          >
            <p v-if="item.role === 'user'" class="whitespace-pre-wrap">{{ item.content }}</p>
            <MarkdownContent v-else-if="item.content" :content="item.content" />
            <details
              v-for="(call, callIndex) in item.tool_calls"
              :key="`${item.id}-tool-${callIndex}`"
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
                class="app-code-content mt-1 max-h-48 overflow-auto whitespace-pre-wrap break-all rounded-md border border-border bg-background p-2 text-foreground"
                >{{ call.arguments_json }}</pre>
              <p class="mt-2 text-sm text-muted-foreground">{{ t('assistant.toolResult') }}</p>
              <pre
                class="app-code-content mt-2 max-h-48 overflow-auto whitespace-pre-wrap break-all rounded-md border border-border bg-background p-2 text-foreground"
                >{{ call.result_json }}</pre>
            </details>
          </div>
          <p
            v-if="item.role === 'user' && item.interrupted"
            class="px-1 text-sm text-[var(--orbit-signal-warning-ink)]"
            data-interrupted-badge="true"
          >
            {{ t('assistant.messageInterrupted') }}
          </p>
          <AssistantMessageFooter
            v-if="item.id !== streamingMessageId && item.content"
            :content="item.content"
            :created-at="item.created_at"
          />
        </article>
      </template>

      <div v-if="pending" class="flex justify-start">
        <div class="dialogue-notice min-w-0 rounded-lg px-4 py-3 text-sm text-muted-foreground">
          <span class="processing-status inline-flex items-center gap-2" role="status">
            <span
              class="app-status-dot animate-pulse bg-[var(--orbit-signal-info)] motion-reduce:animate-none"
              aria-hidden="true"
            />
            {{ t('assistant.thinking') }}
          </span>
          <ul
            v-if="toolActivity.length > 0"
            class="dialogue-tool-call mt-2 space-y-1 border-t pt-2 text-sm"
          >
            <li
              v-for="activity in toolActivity"
              :key="activity.id"
              :class="activity.status === 'failed' ? 'text-[var(--orbit-signal-danger-ink)]' : ''"
            >
              {{ toolActivityText(activity) }}
            </li>
          </ul>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { MessageSquareText } from '@lucide/vue';
  import { nextTick, onUnmounted, ref } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import MarkdownContent from '@/components/ui/MarkdownContent.vue';
  import type { AssistantConversationMessage, ToolActivity } from '../assistantTypes';
  import AssistantMessageFooter from './AssistantMessageFooter.vue';

  const STICKY_BOTTOM_THRESHOLD = 48;

  defineProps<{
    messages: AssistantConversationMessage[];
    streamingMessageId?: string;
    detailLoading: boolean;
    pending: boolean;
    canWrite: boolean;
    toolActivity: ToolActivity[];
  }>();

  const { t } = useI18n();
  const scrollContainer = ref<HTMLElement>();
  const isStickyBottom = ref(true);
  let scrollRafId: number | null = null;

  function handleScroll() {
    const el = scrollContainer.value;
    if (!el) {
      return;
    }
    const distanceToBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
    isStickyBottom.value = distanceToBottom <= STICKY_BOTTOM_THRESHOLD;
  }

  function scheduleScroll() {
    if (scrollRafId !== null) {
      return;
    }
    scrollRafId = requestAnimationFrame(() => {
      scrollRafId = null;
      const el = scrollContainer.value;
      if (el && isStickyBottom.value) {
        el.scrollTop = el.scrollHeight;
      }
    });
  }

  async function scrollToBottom() {
    isStickyBottom.value = true;
    await nextTick();
    scheduleScroll();
  }

  async function scrollIfSticky() {
    if (!isStickyBottom.value) {
      return;
    }
    await nextTick();
    scheduleScroll();
  }

  function messageClass(message: AssistantConversationMessage): string {
    if (message.role === 'user') {
      return message.interrupted
        ? 'dialogue-message-user dialogue-message-interrupted max-w-[88%] text-foreground sm:max-w-[76%]'
        : 'dialogue-message-user max-w-[88%] text-foreground sm:max-w-[76%]';
    }
    return message.interrupted
      ? 'dialogue-message-interrupted w-full text-foreground'
      : 'dialogue-message-assistant w-full text-foreground';
  }

  function toolActivityText(activity: ToolActivity): string {
    if (activity.status === 'failed') {
      return t('assistant.toolFailed', { name: activity.name });
    }
    if (activity.status === 'completed') {
      return t('assistant.toolCompleted', { name: activity.name });
    }
    return t('assistant.toolRunning', { name: activity.name });
  }

  onUnmounted(() => {
    if (scrollRafId !== null) {
      cancelAnimationFrame(scrollRafId);
      scrollRafId = null;
    }
  });

  defineExpose({
    scrollToBottom,
    scrollIfSticky,
    isStickyBottom,
  });
</script>

<style scoped>
  .dialogue-message,
  .dialogue-notice {
    border: 1px solid var(--dialogue-border);
    background: var(--dialogue-surface);
    box-shadow: var(--orbit-shadow-card);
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
</style>
