import { computed, ref, shallowRef, type Ref } from 'vue';
import { assistantApi } from '@/api/assistant/assistant';
import type { AssistantToolCall } from '@/gen/proto/orbit/v1/assistant/assistant';
import { ApiError } from '@/utils/api-error';
import { nowUTC } from '@/utils/time';
import { newAssistantConversationId } from './assistantConversationId';
import { toolsetsForScope, type AssistantScope } from './assistantScope';
import {
  createAssistantClientId,
  formatAssistantError,
  type AssistantConversationMessage,
  type ToolActivity,
} from './assistantTypes';

export interface UseAssistantTurnOptions {
  getProjectId: () => string | null;
  canWrite: Ref<boolean>;
  isBusy: () => boolean;
  activeConversationId: Ref<string | undefined>;
  messages: Ref<AssistantConversationMessage[]>;
  scope: Ref<AssistantScope>;
  readOnly: Ref<boolean>;
  onUserSent?: () => void;
  onStreamingUpdate?: () => void;
  onTurnCompleted?: (projectId: string) => void;
  t: (key: string) => string;
  toast: {
    info: (message: string) => void;
    error: (message: string) => void;
  };
}

export function useAssistantTurn(options: UseAssistantTurnOptions) {
  const turn = shallowRef<AbortController>();
  const pending = computed(() => turn.value !== undefined);
  const streamingMessage = ref<AssistantConversationMessage>();
  const toolActivity = ref<ToolActivity[]>([]);

  let pendingDelta = '';
  let pendingReplace = false;
  let rafId: number | null = null;

  const visibleMessages = computed(() => {
    const streaming = streamingMessage.value;
    if (streaming && (streaming.content || streaming.tool_calls.length > 0)) {
      return [...options.messages.value, streaming];
    }
    return options.messages.value;
  });

  function cancelScheduledFlush() {
    if (rafId !== null) {
      cancelAnimationFrame(rafId);
      rafId = null;
    }
  }

  function flushPendingDelta() {
    cancelScheduledFlush();
    const target = streamingMessage.value;
    if (!target || !pendingDelta) {
      return;
    }
    if (pendingReplace) {
      target.content = pendingDelta;
      pendingReplace = false;
    } else {
      target.content += pendingDelta;
    }
    pendingDelta = '';
    options.onStreamingUpdate?.();
  }

  function scheduleDeltaFlush() {
    if (rafId !== null) {
      return;
    }
    rafId = requestAnimationFrame(() => {
      rafId = null;
      flushPendingDelta();
    });
  }

  function addToolActivity(toolCall: AssistantToolCall | undefined) {
    if (toolCall) {
      toolActivity.value.push({
        id: createAssistantClientId('tool'),
        name: toolCall.name,
        status: 'running',
      });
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

  async function send(rawContent: string, onAccepted?: () => void) {
    const content = rawContent.trim();
    const projectId = options.getProjectId();
    if (!options.canWrite.value || !content || pending.value || options.isBusy()) {
      return;
    }
    if (!projectId) {
      options.toast.error(options.t('assistant.selectProjectRequired'));
      return;
    }

    const conversationId = options.activeConversationId.value ?? newAssistantConversationId();
    const userMessage: AssistantConversationMessage = {
      id: createAssistantClientId('msg'),
      role: 'user',
      content,
      created_at: nowUTC(),
      tool_calls: [],
    };
    const userIndex = options.messages.value.push(userMessage) - 1;
    onAccepted?.();

    const controller = new AbortController();
    const isCurrent = () => turn.value === controller && projectId === options.getProjectId();
    turn.value = controller;

    const responseMessage = ref<AssistantConversationMessage>({
      id: createAssistantClientId('stream'),
      role: 'assistant',
      content: '',
      tool_calls: [],
    });
    streamingMessage.value = responseMessage.value;
    toolActivity.value = [];
    pendingDelta = '';
    pendingReplace = false;
    cancelScheduledFlush();
    options.onUserSent?.();

    try {
      await assistantApi.completeTurnStream(
        projectId,
        {
          conversation_id: conversationId,
          messages: options.messages.value
            .filter((message) => !message.interrupted && message.content.trim())
            .map(({ role, content: messageContent }) => ({
              role,
              content: messageContent,
              tool_calls: [],
            })),
          toolsets: toolsetsForScope(options.scope.value),
          read_only: options.readOnly.value,
        },
        (event) => {
          if (!isCurrent() || controller.signal.aborted) {
            return;
          }
          if (event.type === 'content_delta') {
            pendingDelta += event.delta;
            scheduleDeltaFlush();
          } else if (event.type === 'tool_call_started') {
            flushPendingDelta();
            pendingReplace = true;
            addToolActivity(event.tool_call);
            options.onStreamingUpdate?.();
          } else if (event.type === 'tool_call_completed' && event.tool_call) {
            completeToolActivity(event.tool_call);
            responseMessage.value.tool_calls.push(event.tool_call);
            options.onStreamingUpdate?.();
          } else if (event.type === 'complete') {
            cancelScheduledFlush();
            pendingDelta = '';
            pendingReplace = false;
            responseMessage.value.content = event.message;
            options.onStreamingUpdate?.();
          }
        },
        controller.signal
      );
      if (isCurrent()) {
        flushPendingDelta();
        options.activeConversationId.value = conversationId;
        options.messages.value.push({
          ...responseMessage.value,
          id: createAssistantClientId('msg'),
          created_at: nowUTC(),
        });
        options.onTurnCompleted?.(projectId);
      }
    } catch (error: unknown) {
      if (isCurrent()) {
        flushPendingDelta();
        options.messages.value[userIndex] = { ...userMessage, interrupted: true };
        if (responseMessage.value.content || responseMessage.value.tool_calls.length > 0) {
          options.messages.value.push({
            ...responseMessage.value,
            id: createAssistantClientId('msg'),
            interrupted: true,
            created_at: nowUTC(),
          });
        }
        if (error instanceof ApiError && error.code === 'request_aborted') {
          options.toast.info(options.t('assistant.stopped'));
        } else {
          options.toast.error(formatAssistantError(error, options.t));
        }
      }
    } finally {
      if (isCurrent()) {
        cancelScheduledFlush();
        pendingDelta = '';
        pendingReplace = false;
        turn.value = undefined;
        streamingMessage.value = undefined;
        toolActivity.value = [];
        options.onStreamingUpdate?.();
      }
    }
  }

  function stopGeneration() {
    turn.value?.abort();
  }

  function cancelActiveTurn() {
    cancelScheduledFlush();
    pendingDelta = '';
    pendingReplace = false;
    stopGeneration();
    turn.value = undefined;
    streamingMessage.value = undefined;
    toolActivity.value = [];
  }

  return {
    pending,
    streamingMessage,
    visibleMessages,
    toolActivity,
    send,
    stopGeneration,
    cancelActiveTurn,
  };
}
