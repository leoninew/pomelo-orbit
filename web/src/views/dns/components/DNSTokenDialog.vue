<template>
  <AppDialog
    :open="open"
    :busy="saving"
    :title="t('dns.tokenDialogTitle')"
    width-class="w-[min(520px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="handleSave">
      <div class="space-y-1.5">
        <label :for="inputId" class="app-field-label block">
          {{ t('dns.apiTokenLabel') }}
          <span v-if="!config?.configured" class="text-destructive" aria-hidden="true">*</span>
        </label>
        <AppInput
          :id="inputId"
          v-model="tokenInput"
          :type="showToken ? 'text' : 'password'"
          autocomplete="new-password"
          spellcheck="false"
          :disabled="saving"
          :placeholder="
            config?.configured ? t('dns.apiTokenClearPlaceholder') : t('dns.apiTokenPlaceholder')
          "
          :class="fieldError ? 'app-input-error' : ''"
          :aria-invalid="fieldError ? 'true' : undefined"
          :aria-describedby="fieldError ? `${errorId} ${hintId}` : hintId"
          @input="handleTokenInput"
        >
          <template #trailing>
            <button
              type="button"
              class="app-icon-button size-6 shrink-0"
              :aria-label="showToken ? t('common.hideValue') : t('common.showValue')"
              :title="showToken ? t('common.hideValue') : t('common.showValue')"
              @click="showToken = !showToken"
            >
              <EyeOff v-if="showToken" class="size-4" aria-hidden="true" />
              <Eye v-else class="size-4" aria-hidden="true" />
            </button>
          </template>
        </AppInput>
        <p v-if="fieldError" :id="errorId" class="app-field-error" role="alert">
          {{ fieldErrorMessage }}
        </p>
        <p :id="hintId" class="app-field-hint">
          {{ t('dns.apiTokenHint') }}
        </p>
      </div>

      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>

    <template #footer>
      <AppDialogActions
        :busy="saving"
        :confirm-label="t('common.save')"
        @cancel="handleOpenChange(false)"
        @confirm="handleSave"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { Eye, EyeOff } from '@lucide/vue';
  import { computed, onUnmounted, ref, useId, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { dnsApi } from '@/api/dns/dns';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import { useToast } from '@/composables/useToast';
  import type { DNSConfigResp } from '@/gen/proto/orbit/v1/dns/dns';
  import { ApiError, isAbortError } from '@/utils/api-error';
  import { validateDNSToken, type DNSTokenValidationError } from '../dnsTokenForm';

  const props = defineProps<{
    open: boolean;
    projectId: string | null;
    config: DNSConfigResp | null;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    updated: [config: DNSConfigResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const baseId = useId();
  const inputId = `${baseId}-token`;
  const errorId = `${baseId}-error`;
  const hintId = `${baseId}-hint`;

  const tokenInput = ref('');
  const showToken = ref(false);
  const fieldError = ref<DNSTokenValidationError>('');
  const submitError = ref('');
  const saving = ref(false);

  const fieldErrorMessage = computed(() => {
    if (fieldError.value === 'required') {
      return t('dns.tokenRequired');
    }
    if (fieldError.value === 'invalid') {
      return t('dns.tokenInvalid');
    }
    return '';
  });

  let active = true;
  let requestVersion = 0;
  let requestAbort: AbortController | undefined;

  function syncState(open: boolean) {
    requestVersion += 1;
    requestAbort?.abort();
    requestAbort = undefined;
    tokenInput.value = open ? (props.config?.api_token ?? '') : '';
    showToken.value = false;
    fieldError.value = '';
    submitError.value = '';
    saving.value = false;
  }

  function mapError(error: unknown): string {
    if (error instanceof ApiError && error.code === 'dns_token_in_use_by_gateway') {
      return t('dns.tokenInUseByGateway');
    }
    return error instanceof Error && error.message ? error.message : t('dns.tokenSaveFailed');
  }

  function handleTokenInput() {
    fieldError.value = '';
    submitError.value = '';
  }

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && saving.value) {
      return;
    }
    if (!nextOpen) {
      syncState(false);
    }
    emit('update:open', nextOpen);
  }

  async function handleSave() {
    const projectId = props.projectId;
    if (saving.value || !projectId) {
      return;
    }
    submitError.value = '';
    const isConfigured = Boolean(props.config?.configured);
    fieldError.value = validateDNSToken(tokenInput.value, { allowEmpty: isConfigured });
    if (fieldError.value) {
      return;
    }
    const trimmed = tokenInput.value.trim();
    const previous = (props.config?.api_token ?? '').trim();
    if (trimmed !== '' && isConfigured && trimmed === previous) {
      syncState(false);
      emit('update:open', false);
      return;
    }

    const version = ++requestVersion;
    requestAbort?.abort();
    const controller = new AbortController();
    requestAbort = controller;
    saving.value = true;
    try {
      if (trimmed === '') {
        const cleared = await dnsApi.clearToken(projectId, controller.signal);
        if (!active || requestVersion !== version || props.projectId !== projectId) {
          return;
        }
        syncState(false);
        emit('updated', cleared);
        emit('update:open', false);
        toast.success(t('dns.tokenCleared'));
        return;
      }
      const updated = await dnsApi.updateToken(projectId, trimmed, controller.signal);
      if (!active || requestVersion !== version || props.projectId !== projectId) {
        return;
      }
      syncState(false);
      emit('updated', updated);
      emit('update:open', false);
      if (updated.gateway_uses_dns01) {
        toast.warning(t('dns.tokenReplacedGatewayNotice'), 5000);
      } else {
        toast.success(t('dns.tokenSaved'));
      }
    } catch (error) {
      if (
        !active ||
        requestVersion !== version ||
        props.projectId !== projectId ||
        isAbortError(error)
      ) {
        return;
      }
      submitError.value = mapError(error);
    } finally {
      if (requestAbort === controller) {
        requestAbort = undefined;
      }
      if (active && requestVersion === version) {
        saving.value = false;
      }
    }
  }

  watch(
    () => [props.open, props.projectId, props.config?.api_token] as const,
    ([open]) => {
      syncState(open);
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    requestVersion += 1;
    requestAbort?.abort();
    requestAbort = undefined;
  });
</script>
