import type {
  AssistantConversationDetailResp,
  AssistantConversationListResp,
  AssistantStreamEvent,
  AssistantTurnReq,
} from '@/gen/proto/orbit/v1/assistant/assistant';
import request from '@/utils/request';
import { ApiError } from '@/utils/api-error';
import { readEventStream } from '@/utils/sse-client';

const ASSISTANT_TIMEOUT = 600_000;

export const assistantApi = {
  listConversations(
    projectId: string,
    signal?: AbortSignal
  ): Promise<AssistantConversationListResp> {
    return request.get('/api/assistant/conversation', {
      params: { project_id: projectId },
      signal,
    });
  },

  getConversation(
    projectId: string,
    conversationId: string,
    signal?: AbortSignal
  ): Promise<AssistantConversationDetailResp> {
    return request.get(`/api/assistant/conversation/${encodeURIComponent(conversationId)}`, {
      params: { project_id: projectId },
      signal,
    });
  },

  deleteConversation(
    projectId: string,
    conversationId: string,
    signal?: AbortSignal
  ): Promise<void> {
    return request.delete(`/api/assistant/conversation/${encodeURIComponent(conversationId)}`, {
      params: { project_id: projectId },
      signal,
    });
  },

  async completeTurnStream(
    projectId: string,
    data: AssistantTurnReq,
    onEvent: (event: AssistantStreamEvent) => void,
    signal?: AbortSignal
  ): Promise<void> {
    await readEventStream({
      path: `/api/assistant/turn/stream?project_id=${encodeURIComponent(projectId)}`,
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(data),
      signal,
      timeout: {
        totalTimeoutMs: ASSISTANT_TIMEOUT,
        onTimeout: () =>
          new ApiError(
            'Assistant request timed out.',
            undefined,
            'request_timeout',
            undefined,
            'network'
          ),
      },
      networkErrorMessage: 'Network request failed.',
      contentTypeError: (status) => contractMismatch(status),
      onExternalAbort: () => {
        throw new ApiError('Generation stopped.', undefined, 'request_aborted');
      },
      onUnauthorized: (apiError, handled) =>
        handled
          ? new ApiError(
              'Session expired.',
              apiError.status,
              apiError.code || 'unauthorized',
              apiError.requestId
            )
          : apiError,
      onEventStreamError: () => contractMismatch(),
      onEOF: () => {
        throw contractMismatch();
      },
      onData: (rawData, { stop, isolate }) => {
        const event = parseStreamEvent(rawData);
        isolate(() => onEvent(event));
        if (event.type === 'error') {
          throw new ApiError(event.message, undefined, event.code, event.request_id);
        }
        if (event.type === 'complete') {
          stop();
        }
      },
    });
  },
};

function parseStreamEvent(value: string): AssistantStreamEvent {
  let parsed: unknown;
  try {
    parsed = JSON.parse(value);
  } catch {
    throw contractMismatch();
  }
  if (
    typeof parsed !== 'object' ||
    parsed === null ||
    typeof (parsed as { type?: unknown }).type !== 'string'
  ) {
    throw contractMismatch();
  }

  const event = parsed as AssistantStreamEvent;
  if (
    (event.type === 'content_delta' && typeof event.delta !== 'string') ||
    (event.type === 'complete' && typeof event.message !== 'string') ||
    (event.type === 'error' &&
      (typeof event.message !== 'string' || typeof event.code !== 'string'))
  ) {
    throw contractMismatch();
  }
  return {
    type: event.type,
    message: typeof event.message === 'string' ? event.message : '',
    delta: typeof event.delta === 'string' ? event.delta : '',
    tool_call: parseToolCall(event.tool_call),
    code: typeof event.code === 'string' ? event.code : '',
    request_id: typeof event.request_id === 'string' ? event.request_id : '',
  };
}

function parseToolCall(value: unknown): AssistantStreamEvent['tool_call'] {
  if (value === undefined || value === null) {
    return undefined;
  }
  if (typeof value !== 'object') {
    throw contractMismatch();
  }
  const toolCall = value as Record<string, unknown>;
  if (
    typeof toolCall.name !== 'string' ||
    typeof toolCall.arguments_json !== 'string' ||
    typeof toolCall.result_json !== 'string' ||
    typeof toolCall.is_error !== 'boolean'
  ) {
    throw contractMismatch();
  }
  return {
    name: toolCall.name,
    arguments_json: toolCall.arguments_json,
    result_json: toolCall.result_json,
    is_error: toolCall.is_error,
  };
}

function contractMismatch(status?: number): ApiError {
  return new ApiError(
    'Invalid server response.',
    status,
    'contract_mismatch',
    undefined,
    'contract_mismatch'
  );
}
