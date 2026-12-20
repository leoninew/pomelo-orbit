import runtimeConfig from '@/config';
import { useAuthStore } from '@/stores/auth';
import { EventStreamError, EventStreamParser } from '@/utils/event-stream';
import { handleUnauthorized } from '@/utils/handle-unauthorized';
import { ApiError, toApiError } from '@/utils/api-error';

export type EventStreamTimeout =
  | {
      connectTimeoutMs: number;
      inactivityTimeoutMs: number;
      onTimeout: () => ApiError;
    }
  | {
      totalTimeoutMs: number;
      onTimeout: () => ApiError;
    };

export interface EventStreamContext {
  token: string | null;
  signal: AbortSignal;
  stop: () => void;
  isolate: <T>(fn: () => T) => T;
}

export interface ReadEventStreamOptions {
  path: string;
  method?: 'GET' | 'POST';
  headers?: Record<string, string>;
  body?: BodyInit;
  signal?: AbortSignal;
  timeout: EventStreamTimeout;
  networkErrorMessage: string;
  contentTypeError: (status: number) => ApiError;
  onExternalAbort?: (error: unknown) => never;
  onUnauthorized?: (apiError: ApiError, handled: boolean) => ApiError;
  onEventStreamError?: (error: EventStreamError) => ApiError | null;
  onEOF?: () => void;
  onData: (data: string, context: EventStreamContext) => void;
}

class StreamCallbackError {
  constructor(readonly cause: unknown) {}
}

function isRollingTimeout(
  timeout: EventStreamTimeout
): timeout is Extract<EventStreamTimeout, { connectTimeoutMs: number }> {
  return 'connectTimeoutMs' in timeout;
}

export async function readEventStream(options: ReadEventStreamOptions): Promise<void> {
  const controller = new AbortController();
  let timedOut = false;
  let stopped = false;
  let timer: ReturnType<typeof setTimeout> | undefined;

  const abortFromExternal = () => {
    controller.abort();
  };

  if (options.signal?.aborted) {
    abortFromExternal();
  }
  options.signal?.addEventListener('abort', abortFromExternal, { once: true });

  const scheduleTimeout = (ms: number) => {
    clearTimeout(timer);
    timer = setTimeout(() => {
      timedOut = true;
      controller.abort(options.timeout.onTimeout());
    }, ms);
  };

  if (isRollingTimeout(options.timeout)) {
    scheduleTimeout(options.timeout.connectTimeoutMs);
  } else {
    scheduleTimeout(options.timeout.totalTimeoutMs);
  }

  const headers: Record<string, string> = {
    ...options.headers,
    Accept: 'text/event-stream',
  };
  const token = useAuthStore().syncToken();
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }

  const context: EventStreamContext = {
    token,
    signal: controller.signal,
    stop: () => {
      stopped = true;
    },
    isolate: <T>(fn: () => T): T => {
      try {
        return fn();
      } catch (callbackError: unknown) {
        throw new StreamCallbackError(callbackError);
      }
    },
  };

  let reader: ReadableStreamDefaultReader<Uint8Array> | undefined;
  try {
    if (options.signal?.aborted && options.onExternalAbort) {
      options.onExternalAbort(controller.signal.reason);
    }
    controller.signal.throwIfAborted();

    const response = await fetch(`${runtimeConfig.publicUrl}${options.path}`, {
      method: options.method ?? 'GET',
      headers,
      body: options.body,
      signal: controller.signal,
    });
    if (options.signal?.aborted && options.onExternalAbort) {
      options.onExternalAbort(controller.signal.reason);
    }
    controller.signal.throwIfAborted();

    if (!response.ok) {
      let responseBody: unknown;
      try {
        responseBody = await response.json();
      } catch {
        responseBody = undefined;
      }
      const apiError = toApiError(response.status, responseBody);
      if (response.status === 401 && apiError.kind !== 'contract_mismatch') {
        const handled = handleUnauthorized(token);
        if (options.onUnauthorized) {
          throw options.onUnauthorized(apiError, handled);
        }
      }
      throw apiError;
    }

    const contentType = response.headers.get('content-type')?.toLowerCase() ?? '';
    if (!response.body || !contentType.includes('text/event-stream')) {
      await response.body?.cancel().catch(() => undefined);
      throw options.contentTypeError(response.status);
    }

    if (isRollingTimeout(options.timeout)) {
      scheduleTimeout(options.timeout.inactivityTimeoutMs);
    }

    const decoder = new TextDecoder();
    const parser = new EventStreamParser((data) => {
      if (stopped) {
        return;
      }
      if (options.signal?.aborted && options.onExternalAbort) {
        options.onExternalAbort(controller.signal.reason);
      }
      controller.signal.throwIfAborted();
      options.onData(data, context);
    });

    reader = response.body.getReader();
    for (;;) {
      const { value, done } = await reader.read();
      if (options.signal?.aborted && options.onExternalAbort) {
        options.onExternalAbort(controller.signal.reason);
      }
      controller.signal.throwIfAborted();
      if (!done && isRollingTimeout(options.timeout)) {
        scheduleTimeout(options.timeout.inactivityTimeoutMs);
      }
      parser.feed(decoder.decode(value, { stream: !done }));
      if (stopped) {
        return;
      }
      if (done) {
        parser.finish();
        if (!stopped) {
          options.onEOF?.();
        }
        return;
      }
    }
  } catch (error: unknown) {
    if (error instanceof StreamCallbackError) {
      throw error.cause;
    }
    if (options.signal?.aborted) {
      if (options.onExternalAbort) {
        options.onExternalAbort(error);
      }
      throw error;
    }
    if (timedOut) {
      throw options.timeout.onTimeout();
    }
    if (error instanceof ApiError) {
      throw error;
    }
    if (error instanceof EventStreamError && options.onEventStreamError) {
      const mapped = options.onEventStreamError(error);
      if (mapped) {
        throw mapped;
      }
    }
    throw new ApiError(
      options.networkErrorMessage,
      undefined,
      'network_error',
      undefined,
      'network'
    );
  } finally {
    clearTimeout(timer);
    options.signal?.removeEventListener('abort', abortFromExternal);
    if (!controller.signal.aborted) {
      controller.abort();
    }
    await reader?.cancel().catch(() => undefined);
    reader?.releaseLock();
  }
}
