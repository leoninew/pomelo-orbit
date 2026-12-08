import { defineStore } from 'pinia';
import { ref } from 'vue';
import type {
  AssistantConversation,
  AssistantMessage,
} from '@/gen/proto/orbit/v1/assistant/assistant';

export type AssistantConversationMessage = AssistantMessage & {
  interrupted?: boolean;
};

export const useAssistantStore = defineStore('assistant', () => {
  const messages = ref<AssistantConversationMessage[]>([]);
  const conversations = ref<AssistantConversation[]>([]);
  const activeConversationId = ref<string>();

  function resetConversation() {
    activeConversationId.value = undefined;
    messages.value = [];
  }

  return { messages, conversations, activeConversationId, resetConversation };
});
