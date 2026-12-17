export const AUTH_STATE_CHANGED_CODE = 'auth_state_changed';

export function isAbortError(error: unknown): boolean {
  if (!error || typeof error !== 'object') {
    return false;
  }
  const maybeError = error as { code?: unknown; name?: unknown };
  return maybeError.code === 'ERR_CANCELED' || maybeError.name === 'AbortError';
}

export function isAuthStateChangedError(error: unknown): boolean {
  if (!error || typeof error !== 'object') {
    return false;
  }
  return (error as { code?: unknown }).code === AUTH_STATE_CHANGED_CODE;
}
