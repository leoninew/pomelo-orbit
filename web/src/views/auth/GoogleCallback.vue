<template>
  <div class="flex min-h-screen items-center justify-center bg-background p-4">
    <div class="text-center">
      <template v-if="!failed">
        <div
          class="inline-block h-12 w-12 animate-spin rounded-full border-4 border-primary border-t-transparent"
          aria-hidden="true"
        ></div>
        <p class="mt-4 text-sm text-muted-foreground">{{ message }}</p>
      </template>
      <template v-else>
        <p class="text-sm text-destructive" role="alert">{{ message }}</p>
        <button type="button" class="app-button mt-4" @click="goToLogin">
          {{ t('login.backToLogin') }}
        </button>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { onBeforeUnmount, onMounted, ref } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { authApi } from '@/api/auth/auth';
  import { useToast } from '@/composables/useToast';
  import { useAuthStore } from '@/stores/auth';
  import { resolveLoginRedirect } from '@/utils/login-redirect';
  import { ApiError, isAbortError } from '@/utils/api-error';
  import { AUTH_STATE_CHANGED_CODE, isAuthStateChangedError } from './authErrors';

  const { t } = useI18n();
  const router = useRouter();
  const authStore = useAuthStore();
  const toast = useToast();
  const message = ref(t('login.googleProcessing'));
  const failed = ref(false);

  let active = true;
  let redirectTimer: ReturnType<typeof setTimeout> | undefined;
  let callbackAbort: AbortController | undefined;

  function clearRedirectTimer() {
    if (redirectTimer !== undefined) {
      clearTimeout(redirectTimer);
      redirectTimer = undefined;
    }
  }

  function scheduleLoginRedirect(delayMs: number) {
    clearRedirectTimer();
    if (!active) {
      return;
    }
    redirectTimer = setTimeout(() => {
      redirectTimer = undefined;
      if (active) {
        void router.push('/login');
      }
    }, delayMs);
  }

  function goToLogin() {
    clearRedirectTimer();
    void router.push('/login');
  }

  onBeforeUnmount(() => {
    active = false;
    clearRedirectTimer();
    callbackAbort?.abort();
    callbackAbort = undefined;
  });

  onMounted(async () => {
    const params = new URLSearchParams(window.location.search);
    const code = params.get('code');
    const state = params.get('state');
    const error = params.get('error');
    await router.replace('/google/callback');
    if (!active) {
      return;
    }

    if (error || !code || !state) {
      failed.value = true;
      message.value = t('login.googleCancelled');
      scheduleLoginRedirect(1500);
      return;
    }

    const controller = new AbortController();
    callbackAbort = controller;
    try {
      const response = await authApi.googleCallback({ code, state }, controller.signal);
      if (!active) {
        return;
      }
      authStore.setToken(response.access_token);
      if (!(await authStore.fetchUser(controller.signal))) {
        throw new ApiError(AUTH_STATE_CHANGED_CODE, undefined, AUTH_STATE_CHANGED_CODE);
      }
      if (!active) {
        return;
      }
      toast.success(t('login.loginSuccess'));
      await router.push(resolveLoginRedirect(router, response.redirect));
    } catch (err: unknown) {
      if (!active || isAbortError(err)) {
        return;
      }
      failed.value = true;
      message.value = isAuthStateChangedError(err)
        ? t('login.authStateChanged')
        : err instanceof Error
          ? err.message
          : t('login.googleFailed');
      scheduleLoginRedirect(2000);
    } finally {
      if (callbackAbort === controller) {
        callbackAbort = undefined;
      }
    }
  });
</script>
