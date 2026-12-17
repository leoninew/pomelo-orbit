import type {
  AssistantConversationDetailResp,
  AssistantConversationListResp,
  AssistantStreamEvent,
  AssistantTurnReq,
} from '@/gen/proto/orbit/v1/assistant/assistant';
import runtimeConfig from '@/config';
import { useAuthStore } from '@/stores/auth';
import { EventStreamError, EventStreamParser } from '@/utils/event-stream';
import { handleUnauthorized } from '@/utils/handle-unauthorized';
import request, { ApiError, toApiError } from '@/utils/request';

const ASSISTANT_TIMEOUT = 600_000;

class StreamCallbackError {
  readonly cause: unknown;

  constructor(cause: unknown) {
    this.cause = cause;
  }
}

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
    const controller = new AbortController();
    const abort = () =>
      controller.abort(new ApiError('Generation stopped.', undefined, 'request_aborted'));
    if (signal?.aborted) {
      abort();
    }
    signal?.addEventListener('abort', abort, { once: true });
    const timeoutId = setTimeout(() => {
      controller.abort(
        new ApiError(
          'Assistant request timed out.',
          undefined,
          'request_timeout',
          undefined,
          'network'
        )
      );
    }, ASSISTANT_TIMEOUT);

    try {
      controller.signal.throwIfAborted();
      const headers: Record<string, string> = {
        'Content-Type': 'application/json',
        Accept: 'text/event-stream',
      };
      const token = useAuthStore().syncToken();
      if (token) {
        headers.Authorization = `Bearer ${token}`;
      }
      const response = await fetch(
        `${runtimeConfig.publicUrl}/api/assistant/turn/stream?project_id=${encodeURIComponent(projectId)}`,
        {
          method: 'POST',
          headers,
          body: JSON.stringify(data),
          signal: controller.signal,
        }
      );
      if (!response.ok) {
        await throwStreamResponseError(response, token);
      }
      const contentType = response.headers.get('content-type')?.toLowerCase() ?? '';
      if (!response.body || !contentType.includes('text/event-stream')) {
        throw contractMismatch(response.status);
      }
      await readEventStream(response.body, onEvent, controller.signal);
    } catch (error: unknown) {
      if (error instanceof StreamCallbackError) {
        throw error.cause;
      }
      controller.signal.throwIfAborted();
      if (error instanceof EventStreamError) {
        throw contractMismatch();
      }
      if (error instanceof ApiError) {
        throw error;
      }
      throw new ApiError(
        'Network request failed.',
        undefined,
        'network_error',
        undefined,
        'network'
      );
    } finally {
      clearTimeout(timeoutId);
      signal?.removeEventListener('abort', abort);
      if (!controller.signal.aborted) {
        controller.abort();
      }
    }
  },
};

async function throwStreamResponseError(response: Response, token: string | null): Promise<never> {
  let responseBody: unknown;
  try {
    responseBody = await response.json();
  } catch {
    responseBody = undefined;
  }
  const apiError = toApiError(response.status, responseBody);
  if (
    response.status === 401 &&
    apiError.kind !== 'contract_mismatch' &&
    handleUnauthorized(token)
  ) {
    throw new ApiError(
      'Session expired.',
      response.status,
      apiError.code || 'unauthorized',
      apiError.requestId
    );
  }
  throw apiError;
}

async function readEventStream(
  body: ReadableStream<Uint8Array>,
  onEvent: (event: AssistantStreamEvent) => void,
  signal: AbortSignal
): Promise<void> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let complete = false;
  const parser = new EventStreamParser((data) => {
    if (complete) {
      return;
    }
    signal.throwIfAborted();
    const event = parseStreamEvent(data);
    try {
      onEvent(event);
    } catch (callbackError: unknown) {
      throw new StreamCallbackError(callbackError);
    }
    if (event.type === 'error') {
      throw new ApiError(event.message, undefined, event.code, event.request_id);
    }
    complete = event.type === 'complete';
  });

  try {
    while (true) {
      const { done, value } = await reader.read();
      signal.throwIfAborted();
      parser.feed(decoder.decode(value, { stream: !done }));
      if (complete) {
        return;
      }
      if (done) {
        parser.finish();
        throw contractMismatch();
      }
    }
  } finally {
    await reader.cancel().catch(() => undefined);
    reader.releaseLock();
  }
}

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
