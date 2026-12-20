import type { LogStreamEvent } from '@/gen/proto/orbit/v1/common/log_stream';
import { handleUnauthorized } from '@/utils/handle-unauthorized';
import { ApiError } from '@/utils/api-error';
import { readEventStream } from '@/utils/sse-client';

export interface LogResource {
  projectId: string;
  path: string;
  params?: Record<string, string>;
  kind: 'file' | 'container';
}

const CONNECT_TIMEOUT = 15_000;
const INACTIVITY_TIMEOUT = 45_000;
const EVENT_TYPES = new Set([
  'ready',
  'chunk',
  'waiting',
  'source_changed',
  'gap',
  'complete',
  'error',
]);

export function logResourceKey(resource: LogResource) {
  return JSON.stringify([
    resource.projectId,
    resource.kind,
    resource.path,
    Object.entries(resource.params ?? {}).sort(([a], [b]) => a.localeCompare(b)),
  ]);
}

function logContractMismatch(message: string, status?: number): ApiError {
  return new ApiError(message, status, 'contract_mismatch', undefined, 'contract_mismatch');
}

export async function readLogStream(
  resource: LogResource,
  cursor: string,
  signal: AbortSignal,
  onEvent: (event: LogStreamEvent) => void
) {
  const params = new URLSearchParams({ ...resource.params, project_id: resource.projectId });
  if (cursor) {
    params.set('cursor', cursor);
  }
  await readEventStream({
    path: `${resource.path}?${params}`,
    signal,
    timeout: {
      connectTimeoutMs: CONNECT_TIMEOUT,
      inactivityTimeoutMs: INACTIVITY_TIMEOUT,
      onTimeout: () =>
        new ApiError('Log stream timed out', undefined, 'network_error', undefined, 'network'),
    },
    networkErrorMessage: 'Log connection interrupted',
    contentTypeError: (status) => logContractMismatch('Invalid log stream response', status),
    onEventStreamError: (error) =>
      error.code !== 'incomplete' ? logContractMismatch(error.message) : null,
    onData: (data, { token }) => {
      let event: LogStreamEvent;
      try {
        event = JSON.parse(data) as LogStreamEvent;
      } catch {
        throw logContractMismatch('Invalid log event');
      }
      if (
        !event ||
        !EVENT_TYPES.has(event.type) ||
        (event.type === 'chunk' && (!event.source_id || typeof event.data_base64 !== 'string'))
      ) {
        throw logContractMismatch('Invalid log event');
      }
      if (event.type === 'error' && event.http_status === 401) {
        handleUnauthorized(token);
      }
      onEvent(event);
    },
  });
}
