import { defineStore } from 'pinia';
import { computed, onScopeDispose, ref } from 'vue';
import { authApi } from '@/api/auth/auth';
import type { UserInfoResp } from '@/gen/proto/orbit/v1/auth/auth';
import { getRawItem, getStorage, removeRawItem, setRawItem } from '@/stores/storage';
import { ApiError } from '@/utils/api-error';

const TOKEN_KEY = 'pomelo_orbit_token';
export const AUTH_STATE_CHANGED_CODE = 'auth_state_changed';

export const useAuthStore = defineStore('auth', () => {
  const token = ref(getRawItem(TOKEN_KEY));
  const user = ref<UserInfoResp>();
  let fetchSeq = 0;
  let logoutInFlight: Promise<void> | undefined;

  const isAuthenticated = computed(() => !!token.value);

  // Read storage before requests as well: a suspended tab may not have handled
  // the storage event yet when the user resumes it.
  function syncToken() {
    const storedToken = getRawItem(TOKEN_KEY);
    if (token.value !== storedToken) {
      fetchSeq += 1;
      token.value = storedToken;
      user.value = undefined;
    }
    return token.value;
  }

  function onStorage(event: StorageEvent) {
    const storage = getStorage();
    if (
      storage &&
      event.storageArea === storage &&
      (event.key === TOKEN_KEY || event.key === null)
    ) {
      syncToken();
    }
  }
  window.addEventListener('storage', onStorage);
  onScopeDispose(() => window.removeEventListener('storage', onStorage));

  function hasPermission(permission: string) {
    return user.value?.permissions.includes(permission) ?? false;
  }

  function setToken(newToken: string) {
    setRawItem(TOKEN_KEY, newToken);
    syncToken();
  }

  function clearToken() {
    fetchSeq += 1;
    token.value = null;
    user.value = undefined;
    removeRawItem(TOKEN_KEY);
  }

  async function login(
    email: string,
    password: string,
    csrfToken: string,
    turnstileToken?: string,
    signal?: AbortSignal
  ) {
    const response = await authApi.login(
      {
        email,
        password,
        csrf_token: csrfToken,
        turnstile_token: turnstileToken ?? '',
      },
      signal
    );
    setToken(response.access_token);
    if (!(await fetchUser(signal))) {
      throw new ApiError(AUTH_STATE_CHANGED_CODE, undefined, AUTH_STATE_CHANGED_CODE);
    }
    return response;
  }

  async function logout() {
    if (logoutInFlight) {
      return logoutInFlight;
    }
    const requestToken = syncToken();
    if (!requestToken) {
      clearToken();
      return;
    }
    const task = (async () => {
      try {
        await authApi.logout({});
      } catch {
        // Always clear local session if token is unchanged even when server logout fails.
      } finally {
        if (syncToken() === requestToken) {
          clearToken();
        }
      }
    })();
    logoutInFlight = task;
    try {
      await task;
    } finally {
      if (logoutInFlight === task) {
        logoutInFlight = undefined;
      }
    }
  }

  async function fetchUser(signal?: AbortSignal) {
    const requestToken = syncToken();
    if (!requestToken) {
      return undefined;
    }
    const seq = ++fetchSeq;
    // Authentication failures are handled by the request boundary. Network and
    // server failures must propagate without deleting a valid session.
    const userInfo = await authApi.getCurrentUser(signal);
    if (seq === fetchSeq && syncToken() === requestToken) {
      user.value = userInfo;
      return userInfo;
    }
    return undefined;
  }

  async function changePassword(oldPassword: string, newPassword: string, signal?: AbortSignal) {
    await authApi.changePassword(
      {
        old_password: oldPassword,
        new_password: newPassword,
      },
      signal
    );
  }

  return {
    token,
    user,
    isAuthenticated,
    hasPermission,
    setToken,
    syncToken,
    clearToken,
    login,
    logout,
    fetchUser,
    changePassword,
  };
});
