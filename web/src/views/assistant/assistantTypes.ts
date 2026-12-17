import type { AssistantMessage } from '@/gen/proto/orbit/v1/assistant/assistant';
import { ApiError } from '@/utils/request';

export type AssistantConversationMessage = AssistantMessage & {
  id: string;
  interrupted?: boolean;
};

export type ToolActivity = {
  id: string;
  name: string;
  status: 'running' | 'completed' | 'failed';
};

let idCounter = 0;

export function createAssistantClientId(prefix: string): string {
  idCounter += 1;
  return `${prefix}-${idCounter}`;
}

export function attachMessageIds(
  conversationId: string,
  messages: AssistantMessage[]
): AssistantConversationMessage[] {
  return messages.map((message, index) => ({
    ...message,
    id: `${conversationId}:${index}:${createAssistantClientId('msg')}`,
  }));
}

export function isAbortError(error: unknown): boolean {
  if (error instanceof ApiError && error.code === 'request_aborted') {
    return true;
  }
  if (error instanceof DOMException && error.name === 'AbortError') {
    return true;
  }
  return Boolean(
    error &&
    typeof error === 'object' &&
    'code' in error &&
    (error as { code?: unknown }).code === 'ERR_CANCELED'
  );
}

export function formatAssistantError(
  error: unknown,
  t: (key: string) => string,
  fallbackKey = 'assistant.sendFailed'
): string {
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
    if (error.code === 'network_error') {
      return t('assistant.networkError');
    }
    if (error.code === 'contract_mismatch') {
      return t('assistant.contractMismatch');
    }
    if (error.code === 'unauthorized' || error.status === 401) {
      return t('assistant.unauthorized');
    }
    return error.message || t(fallbackKey);
  }
  return error instanceof Error ? error.message : t(fallbackKey);
}
