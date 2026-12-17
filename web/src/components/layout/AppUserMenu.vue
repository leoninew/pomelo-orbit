<template>
  <DropdownMenuRoot>
    <DropdownMenuTrigger
      class="app-user-menu-trigger flex h-10 min-w-0 cursor-pointer items-center gap-2 rounded-md px-2 text-sm text-foreground outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring"
      :class="collapsed ? 'w-10 justify-center' : 'flex-1'"
      :aria-label="t('app.userMenuAria')"
      :title="collapsed ? authStore.user?.username : undefined"
    >
      <CircleUserRound class="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />
      <span v-if="!collapsed" class="min-w-0 flex-1 truncate text-left">
        {{ authStore.user?.username }}
      </span>
      <ChevronUp
        v-if="!collapsed"
        class="size-4 shrink-0 text-muted-foreground"
        aria-hidden="true"
      />
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent
        class="app-popover-content min-w-52 max-w-[calc(100vw-32px)] overflow-y-auto"
        side="top"
        align="start"
        :side-offset="8"
        :collision-padding="16"
      >
        <DropdownMenuItem
          class="app-option-item justify-start gap-2"
          @select="isAboutDialogOpen = true"
        >
          <CircleHelp class="size-4" aria-hidden="true" />
          {{ t('app.about') }}
        </DropdownMenuItem>
        <DropdownMenuSeparator class="mx-2 my-1 h-px bg-border" />
        <DropdownMenuItem class="app-option-item justify-start gap-2" @select="openPasswordDialog">
          <KeyRound class="size-4" aria-hidden="true" />
          {{ t('user.changePassword') }}
        </DropdownMenuItem>
        <DropdownMenuItem
          class="app-option-item justify-start gap-2"
          :disabled="loggingOut"
          @select="handleLogout"
        >
          <LogOut class="size-4" aria-hidden="true" />
          {{ t('user.logout') }}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>

  <AppDialog
    :open="isPasswordDialogOpen"
    :title="t('settings.passwordDialog.title')"
    @update:open="handlePasswordDialogOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="handleChangePassword">
      <div class="space-y-1.5">
        <label :for="oldPasswordId" class="app-field-label block">
          {{ t('settings.passwordDialog.oldPassword') }}
        </label>
        <AppInput
          :id="oldPasswordId"
          v-model="passwordForm.old_password"
          type="password"
          autocomplete="current-password"
          :clearable="false"
          :disabled="passwordLoading"
          :aria-invalid="passwordErrors.old_password ? 'true' : undefined"
          :aria-describedby="passwordErrors.old_password ? oldPasswordErrorId : undefined"
          :placeholder="t('settings.passwordDialog.oldPasswordPlaceholder')"
          :class="passwordErrors.old_password ? 'app-input-error' : ''"
          @update:model-value="clearFieldError('old_password')"
        />
        <p
          v-if="passwordErrors.old_password"
          :id="oldPasswordErrorId"
          class="app-field-error"
          role="alert"
        >
          {{ passwordErrors.old_password }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label :for="newPasswordId" class="app-field-label block">
          {{ t('settings.passwordDialog.newPassword') }}
        </label>
        <AppInput
          :id="newPasswordId"
          v-model="passwordForm.new_password"
          type="password"
          autocomplete="new-password"
          :clearable="false"
          :disabled="passwordLoading"
          :aria-invalid="passwordErrors.new_password ? 'true' : undefined"
          :aria-describedby="passwordErrors.new_password ? newPasswordErrorId : undefined"
          :placeholder="t('settings.passwordDialog.newPasswordPlaceholder')"
          :class="passwordErrors.new_password ? 'app-input-error' : ''"
          @update:model-value="clearFieldError('new_password')"
        />
        <p
          v-if="passwordErrors.new_password"
          :id="newPasswordErrorId"
          class="app-field-error"
          role="alert"
        >
          {{ passwordErrors.new_password }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label :for="confirmPasswordId" class="app-field-label block">
          {{ t('settings.passwordDialog.confirmPassword') }}
        </label>
        <AppInput
          :id="confirmPasswordId"
          v-model="passwordForm.confirm_password"
          type="password"
          autocomplete="new-password"
          :clearable="false"
          :disabled="passwordLoading"
          :aria-invalid="passwordErrors.confirm_password ? 'true' : undefined"
          :aria-describedby="passwordErrors.confirm_password ? confirmPasswordErrorId : undefined"
          :placeholder="t('settings.passwordDialog.confirmPasswordPlaceholder')"
          :class="passwordErrors.confirm_password ? 'app-input-error' : ''"
          @update:model-value="clearFieldError('confirm_password')"
        />
        <p
          v-if="passwordErrors.confirm_password"
          :id="confirmPasswordErrorId"
          class="app-field-error"
          role="alert"
        >
          {{ passwordErrors.confirm_password }}
        </p>
      </div>
      <button
        type="submit"
        class="sr-only"
        tabindex="-1"
        aria-hidden="true"
        :disabled="passwordLoading"
      />
      <p v-if="passwordSubmitError" class="app-field-error" role="alert">
        {{ passwordSubmitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="passwordLoading"
        @cancel="handlePasswordDialogOpenChange(false)"
        @confirm="handleChangePassword"
      />
    </template>
  </AppDialog>

  <AppDialog
    v-model:open="isAboutDialogOpen"
    :title="t('app.about')"
    width-class="w-[min(400px,calc(100vw-32px))]"
  >
    <div class="flex items-center justify-center gap-4">
      <img src="/logo-128.png" alt="" aria-hidden="true" class="size-14" width="56" height="56" />
      <div>
        <p class="text-base font-medium text-foreground">Pomelo Orbit</p>
        <p class="mt-1 text-sm text-muted-foreground">
          {{ t('app.versionLabel', { version: runtimeConfig.appVersion }) }}
        </p>
      </div>
    </div>
    <div
      class="flex flex-wrap items-center justify-center gap-x-4 gap-y-2 border-t border-border pt-4 text-sm"
    >
      <a
        class="app-link inline-flex items-center gap-1.5"
        href="https://github.com/leoninew/pomelo-orbit"
        target="_blank"
        rel="noreferrer"
      >
        <Code2 class="size-4" aria-hidden="true" />
        {{ t('app.repository') }}
      </a>
      <a
        class="app-link inline-flex items-center gap-1.5"
        href="https://github.com/leoninew/pomelo-orbit/tree/develop/docs"
        target="_blank"
        rel="noreferrer"
      >
        <BookOpenText class="size-4" aria-hidden="true" />
        {{ t('app.documentation') }}
      </a>
      <a
        class="app-link inline-flex items-center gap-1.5"
        href="https://github.com/leoninew/pomelo-orbit/blob/develop/LICENSE"
        target="_blank"
        rel="noreferrer"
      >
        <Scale class="size-4" aria-hidden="true" />
        MIT License
      </a>
    </div>
  </AppDialog>
</template>

<script setup lang="ts">
  import {
    BookOpenText,
    ChevronUp,
    CircleHelp,
    CircleUserRound,
    Code2,
    KeyRound,
    LogOut,
    Scale,
  } from '@lucide/vue';
  import {
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuPortal,
    DropdownMenuRoot,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
  } from 'reka-ui';
  import { onBeforeUnmount, reactive, ref, useId } from 'vue';
  import { useRouter } from 'vue-router';
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import { useAuthStore } from '@/stores/auth';
  import { useProjectStore } from '@/stores/project';
  import { useProjectInitializationStore } from '@/stores/projectInitialization';
  import { useToast } from '@/composables/useToast';
  import runtimeConfig from '@/config';
  import {
    emptyPasswordChangeErrors,
    emptyPasswordChangeInput,
    hasPasswordChangeErrors,
    isAbortError,
    validatePasswordChangeForm,
    type PasswordChangeField,
  } from './passwordChangeForm';

  defineProps<{ collapsed?: boolean }>();

  const router = useRouter();
  const authStore = useAuthStore();
  const projectStore = useProjectStore();
  const projectInitializationStore = useProjectInitializationStore();
  const { t } = useI18n({ useScope: 'global' });
  const toast = useToast();

  const fieldPrefix = useId();
  const oldPasswordId = `${fieldPrefix}-old-password`;
  const oldPasswordErrorId = `${oldPasswordId}-error`;
  const newPasswordId = `${fieldPrefix}-new-password`;
  const newPasswordErrorId = `${newPasswordId}-error`;
  const confirmPasswordId = `${fieldPrefix}-confirm-password`;
  const confirmPasswordErrorId = `${confirmPasswordId}-error`;

  const isPasswordDialogOpen = ref(false);
  const isAboutDialogOpen = ref(false);
  const passwordLoading = ref(false);
  const loggingOut = ref(false);
  const passwordForm = reactive(emptyPasswordChangeInput());
  const passwordErrors = reactive(emptyPasswordChangeErrors());
  const passwordSubmitError = ref('');

  let active = true;
  let passwordAbort: AbortController | undefined;

  function resetPasswordForm() {
    Object.assign(passwordForm, emptyPasswordChangeInput());
    Object.assign(passwordErrors, emptyPasswordChangeErrors());
    passwordSubmitError.value = '';
  }

  function openPasswordDialog() {
    resetPasswordForm();
    isPasswordDialogOpen.value = true;
  }

  function handlePasswordDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen) {
      if (passwordLoading.value) {
        return;
      }
      isPasswordDialogOpen.value = false;
      resetPasswordForm();
      return;
    }
    openPasswordDialog();
  }

  function clearFieldError(field: PasswordChangeField) {
    passwordErrors[field] = '';
    passwordSubmitError.value = '';
  }

  async function handleChangePassword() {
    if (passwordLoading.value) {
      return;
    }
    passwordSubmitError.value = '';
    const errors = validatePasswordChangeForm(passwordForm, t);
    Object.assign(passwordErrors, errors);
    if (hasPasswordChangeErrors(errors)) {
      return;
    }

    passwordLoading.value = true;
    const controller = new AbortController();
    passwordAbort = controller;

    try {
      await authStore.changePassword(
        passwordForm.old_password,
        passwordForm.new_password,
        controller.signal
      );
      if (!active) {
        return;
      }
      toast.success(t('settings.passwordDialog.changeSuccess'));
      isPasswordDialogOpen.value = false;
      resetPasswordForm();
    } catch (error) {
      if (!active || isAbortError(error)) {
        return;
      }
      passwordSubmitError.value =
        error instanceof Error && error.message
          ? error.message
          : t('settings.passwordDialog.changeFailed');
    } finally {
      if (passwordAbort === controller) {
        passwordAbort = undefined;
      }
      if (active) {
        passwordLoading.value = false;
      }
    }
  }

  async function handleLogout() {
    if (loggingOut.value) {
      return;
    }
    loggingOut.value = true;
    try {
      projectStore.clearProjects();
      projectInitializationStore.clear();
      await authStore.logout();
      await router.replace('/login');
    } finally {
      if (active) {
        loggingOut.value = false;
      }
    }
  }

  onBeforeUnmount(() => {
    active = false;
    passwordAbort?.abort();
    passwordAbort = undefined;
    resetPasswordForm();
  });
</script>
