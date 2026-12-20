export const AUTH_STATE_CHANGED_CODE = 'auth_state_changed';

export function isAuthStateChangedError(error: unknown): boolean {
  if (!error || typeof error !== 'object') {
    return false;
  }
  return (error as { code?: unknown }).code === AUTH_STATE_CHANGED_CODE;
}
