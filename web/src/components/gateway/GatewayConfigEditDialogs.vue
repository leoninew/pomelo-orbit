<template>
  <AppDialog
    :open="isOpen"
    :title="dialogTitle"
    :width-class="dialogWidthClass"
    @update:open="handleOpenChange"
  >
    <form novalidate @submit.prevent="submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />

      <div v-if="section === 'basicInfo'" class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div class="space-y-1.5">
          <label class="app-field-label block" for="gateway-edit-name">
            {{ t('gateway.fields.name') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="gateway-edit-name"
            v-model="form.name"
            type="text"
            :class="errors.name ? 'app-input-error' : ''"
            :aria-invalid="errors.name ? 'true' : undefined"
            :aria-describedby="errors.name ? 'gateway-edit-name-error' : undefined"
            @input="clearError('name')"
          />
          <p v-if="errors.name" id="gateway-edit-name-error" class="app-field-error" role="alert">
            {{ validationMessage(errors.name) }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="gateway-edit-code">
            {{ t('gateway.fields.code') }}
          </label>
          <AppInput
            id="gateway-edit-code"
            :model-value="gateway?.code || ''"
            type="text"
            readonly
          />
        </div>
        <div class="space-y-1.5 sm:col-span-2">
          <label class="app-field-label block" for="gateway-edit-internal-domain">
            {{ t('gateway.fields.internalDomain') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="gateway-edit-internal-domain"
            v-model="form.internal_domain"
            type="text"
            :class="errors.internal_domain ? 'app-input-error' : ''"
            :aria-invalid="errors.internal_domain ? 'true' : undefined"
            :aria-describedby="
              errors.internal_domain ? 'gateway-edit-internal-domain-error' : undefined
            "
            @input="clearError('internal_domain')"
          />
          <p
            v-if="errors.internal_domain"
            id="gateway-edit-internal-domain-error"
            class="app-field-error"
            role="alert"
          >
            {{ validationMessage(errors.internal_domain) }}
          </p>
        </div>
        <div class="space-y-1.5 sm:col-span-2">
          <label class="app-field-label block" for="gateway-edit-external-domain">
            {{ t('gateway.fields.externalDomain') }}
          </label>
          <AppInput
            id="gateway-edit-external-domain"
            v-model="form.external_domain"
            type="text"
            :class="errors.external_domain ? 'app-input-error' : ''"
            :placeholder="t('gateway.placeholders.externalDomain')"
            :aria-invalid="errors.external_domain ? 'true' : undefined"
            :aria-describedby="
              errors.external_domain ? 'gateway-edit-external-domain-error' : undefined
            "
            @input="clearError('external_domain')"
          />
          <p
            v-if="errors.external_domain"
            id="gateway-edit-external-domain-error"
            class="app-field-error"
            role="alert"
          >
            {{ validationMessage(errors.external_domain) }}
          </p>
        </div>
      </div>

      <div v-else-if="section === 'traefikApi'" class="space-y-4">
        <div class="space-y-1.5">
          <label class="app-field-label block" for="gateway-edit-rest-api-url">
            {{ t('gateway.fields.restApiUrl') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="gateway-edit-rest-api-url"
            v-model="form.rest_api_url"
            type="url"
            :class="errors.rest_api_url ? 'app-input-error' : ''"
            :aria-invalid="errors.rest_api_url ? 'true' : undefined"
            :aria-describedby="errors.rest_api_url ? 'gateway-edit-rest-api-url-error' : undefined"
            @input="clearError('rest_api_url')"
          />
          <p
            v-if="errors.rest_api_url"
            id="gateway-edit-rest-api-url-error"
            class="app-field-error"
            role="alert"
          >
            {{ validationMessage(errors.rest_api_url) }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="gateway-edit-rest-api-host-url">
            {{ t('gateway.fields.restApiHostUrl') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="gateway-edit-rest-api-host-url"
            v-model="form.rest_api_host_url"
            type="url"
            :class="errors.rest_api_host_url ? 'app-input-error' : ''"
            :aria-invalid="errors.rest_api_host_url ? 'true' : undefined"
            :aria-describedby="
              errors.rest_api_host_url ? 'gateway-edit-rest-api-host-url-error' : undefined
            "
            @input="clearError('rest_api_host_url')"
          />
          <p
            v-if="errors.rest_api_host_url"
            id="gateway-edit-rest-api-host-url-error"
            class="app-field-error"
            role="alert"
          >
            {{ validationMessage(errors.rest_api_host_url) }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="gateway-edit-rest-ready-timeout">
            {{ t('gateway.fields.restReadyTimeout') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="gateway-edit-rest-ready-timeout"
            v-model="form.rest_ready_timeout_seconds"
            type="number"
            min="1"
            max="300"
            :class="errors.rest_ready_timeout_seconds ? 'app-input-error' : ''"
            :aria-invalid="errors.rest_ready_timeout_seconds ? 'true' : undefined"
            :aria-describedby="
              errors.rest_ready_timeout_seconds
                ? 'gateway-edit-rest-ready-timeout-error'
                : undefined
            "
            @input="clearError('rest_ready_timeout_seconds')"
          />
          <p
            v-if="errors.rest_ready_timeout_seconds"
            id="gateway-edit-rest-ready-timeout-error"
            class="app-field-error"
            role="alert"
          >
            {{ validationMessage(errors.rest_ready_timeout_seconds) }}
          </p>
        </div>
      </div>

      <div v-else-if="section === 'ingressDefaults'" class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div class="space-y-1.5">
          <label class="app-field-label block" for="gateway-edit-entrypoint">
            {{ t('gateway.fields.defaultEntrypoint') }}
          </label>
          <SelectControl
            id="gateway-edit-entrypoint"
            :model-value="form.default_entrypoint"
            :options="GATEWAY_ENTRYPOINT_OPTIONS"
            :invalid="Boolean(errors.default_entrypoint)"
            :aria-invalid="errors.default_entrypoint ? 'true' : undefined"
            :aria-describedby="
              errors.default_entrypoint ? 'gateway-edit-entrypoint-error' : undefined
            "
            @update:model-value="
              form.default_entrypoint = String($event);
              clearError('default_entrypoint');
            "
          />
          <p
            v-if="errors.default_entrypoint"
            id="gateway-edit-entrypoint-error"
            class="app-field-error"
            role="alert"
          >
            {{ validationMessage(errors.default_entrypoint) }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="gateway-edit-tls-mode">
            {{ t('gateway.fields.tlsMode') }}
          </label>
          <SelectControl
            id="gateway-edit-tls-mode"
            :model-value="form.tls_mode"
            :options="GATEWAY_TLS_MODE_OPTIONS"
            :invalid="Boolean(errors.tls_mode)"
            :aria-invalid="errors.tls_mode ? 'true' : undefined"
            :aria-describedby="errors.tls_mode ? 'gateway-edit-tls-mode-error' : undefined"
            @update:model-value="
              form.tls_mode = String($event);
              clearError('tls_mode');
            "
          />
          <p
            v-if="errors.tls_mode"
            id="gateway-edit-tls-mode-error"
            class="app-field-error"
            role="alert"
          >
            {{ validationMessage(errors.tls_mode) }}
          </p>
        </div>
      </div>

      <div
        v-else-if="section === 'routeCertificates'"
        class="grid grid-cols-1 gap-4 sm:grid-cols-2"
      >
        <div class="space-y-1.5">
          <label class="app-field-label block" for="gateway-edit-acme-profile">
            {{ t('gateway.fields.acmeProfile') }}
          </label>
          <SelectControl
            id="gateway-edit-acme-profile"
            :model-value="acmeProfileValue"
            :options="acmeProfileOptions"
            :invalid="Boolean(errors.acme_profile)"
            :aria-invalid="errors.acme_profile ? 'true' : undefined"
            :aria-describedby="errors.acme_profile ? 'gateway-edit-acme-profile-error' : undefined"
            @update:model-value="handleAcmeProfileChange"
          />
          <p
            v-if="errors.acme_profile"
            id="gateway-edit-acme-profile-error"
            class="app-field-error"
            role="alert"
          >
            {{ validationMessage(errors.acme_profile) }}
          </p>
        </div>
        <div v-if="form.acme_profile" class="space-y-1.5">
          <label class="app-field-label block" for="gateway-edit-acme-email">
            {{ t('gateway.fields.acmeEmail') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="gateway-edit-acme-email"
            v-model="form.acme_email"
            type="email"
            :class="errors.acme_email ? 'app-input-error' : ''"
            :aria-invalid="errors.acme_email ? 'true' : undefined"
            :aria-describedby="errors.acme_email ? 'gateway-edit-acme-email-error' : undefined"
            @input="clearError('acme_email')"
          />
          <p
            v-if="errors.acme_email"
            id="gateway-edit-acme-email-error"
            class="app-field-error"
            role="alert"
          >
            {{ validationMessage(errors.acme_email) }}
          </p>
        </div>
        <div v-if="usesDNS" class="space-y-1.5">
          <label class="app-field-label block" for="gateway-edit-dns-api-token">
            {{ t('gateway.fields.dnsApiToken') }}
            <span v-if="!hasStoredDnsApiToken" class="text-destructive">*</span>
          </label>
          <AppInput
            id="gateway-edit-dns-api-token"
            v-model="form.dns_api_token"
            :type="isTokenVisible ? 'text' : 'password'"
            autocomplete="new-password"
            spellcheck="false"
            :placeholder="hasStoredDnsApiToken ? t('common.emptyKeepUnchanged') : undefined"
            :class="errors.dns_api_token ? 'app-input-error' : ''"
            :aria-invalid="errors.dns_api_token ? 'true' : undefined"
            :aria-describedby="
              errors.dns_api_token ? 'gateway-edit-dns-api-token-error' : undefined
            "
            @input="clearError('dns_api_token')"
          >
            <template #trailing>
              <button
                type="button"
                class="app-icon-button size-6 shrink-0"
                :aria-label="isTokenVisible ? t('common.hideValue') : t('common.showValue')"
                :title="isTokenVisible ? t('common.hideValue') : t('common.showValue')"
                @click="isTokenVisible = !isTokenVisible"
              >
                <EyeOff v-if="isTokenVisible" class="size-4" />
                <Eye v-else class="size-4" />
              </button>
            </template>
          </AppInput>
          <p
            v-if="errors.dns_api_token"
            id="gateway-edit-dns-api-token-error"
            class="app-field-error"
            role="alert"
          >
            {{ validationMessage(errors.dns_api_token) }}
          </p>
        </div>
      </div>

      <p v-if="submitError" class="app-field-error mt-3" role="alert">
        {{ submitError }}
      </p>
    </form>

    <template #footer>
      <AppDialogActions :busy="isBusy" @cancel="close" @confirm="submit" />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { Eye, EyeOff } from '@lucide/vue';
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { gatewayApi } from '@/api/gateway/gateway';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { GatewayResp } from '@/gen/proto/orbit/v1/gateway/gateway';
  import {
    acmeProfileSelectValue,
    buildGatewayAcmeProfileOptions,
    emptyGatewayConfigForm,
    GATEWAY_ENTRYPOINT_OPTIONS,
    GATEWAY_TLS_MODE_OPTIONS,
    gatewayConfigFormFromResponse,
    gatewaySectionUpdateRequest,
    normalizeGatewayAcmeProfile,
    usesDNSProfile,
    validateGatewayConfigSection,
    type GatewayConfigForm,
    type GatewayConfigFormErrors,
    type GatewayConfigSection,
  } from './gatewayConfigForm';

  const SECTION_TITLE_KEYS: Record<GatewayConfigSection, string> = {
    basicInfo: 'gateway.dialog.editBasicInfo',
    traefikApi: 'gateway.dialog.editTraefikApi',
    ingressDefaults: 'gateway.dialog.editIngressDefaults',
    routeCertificates: 'gateway.dialog.editRouteCertificates',
  };

  const props = withDefaults(
    defineProps<{
      section: GatewayConfigSection | null;
      gateway: GatewayResp | null;
      projectId: string | null;
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:section': [section: GatewayConfigSection | null];
    'update:busy': [busy: boolean];
    saved: [gateway: GatewayResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();

  const form = reactive<GatewayConfigForm>(emptyGatewayConfigForm());
  const errors = reactive<GatewayConfigFormErrors>({});
  const submitError = ref('');
  const saving = ref(false);
  const isTokenVisible = ref(false);

  const isOpen = computed(() => props.section !== null && props.gateway !== null);
  const isBusy = computed(() => saving.value || props.busy);
  const dialogTitle = computed(() => (props.section ? t(SECTION_TITLE_KEYS[props.section]) : ''));
  const dialogWidthClass = computed(() =>
    props.section === 'ingressDefaults'
      ? 'w-[min(520px,calc(100vw-32px))]'
      : 'w-[min(640px,calc(100vw-32px))]'
  );
  const acmeProfileOptions = computed(() => buildGatewayAcmeProfileOptions(t));
  const acmeProfileValue = computed(() => acmeProfileSelectValue(form.acme_profile));
  const usesDNS = computed(() => usesDNSProfile(form.acme_profile));
  const hasStoredDnsApiToken = computed(() => Boolean(props.gateway?.has_dns_api_token));

  function replaceErrors(next: GatewayConfigFormErrors) {
    for (const field of Object.keys(errors)) {
      delete errors[field];
    }
    Object.assign(errors, next);
  }

  function clearError(field: string) {
    delete errors[field];
  }

  function validationMessage(error: string) {
    return t(`gateway.validation.${error}`);
  }

  function resetDialogState() {
    replaceErrors({});
    submitError.value = '';
    isTokenVisible.value = false;
  }

  watch(
    () => props.section,
    (section) => {
      resetDialogState();
      if (section && props.gateway) {
        Object.assign(form, gatewayConfigFormFromResponse(props.gateway));
      }
    },
    { immediate: true }
  );

  function close() {
    if (!saving.value) {
      emit('update:section', null);
    }
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      close();
    }
  }

  function handleAcmeProfileChange(value: string | number) {
    form.acme_profile = normalizeGatewayAcmeProfile(String(value));
    clearError('acme_profile');
    if (!form.acme_profile) {
      clearError('acme_email');
    }
    if (!usesDNSProfile(form.acme_profile)) {
      clearError('dns_api_token');
    }
  }

  async function submit() {
    const current = props.gateway;
    const section = props.section;
    if (!current || !section || isBusy.value) {
      return;
    }
    submitError.value = '';
    const nextErrors = validateGatewayConfigSection(current, section, form);
    replaceErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) {
      return;
    }
    if (!props.projectId) {
      submitError.value = t('gateway.toast.loadDetailFailed');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await gatewayApi.update(
        props.projectId,
        current.id,
        gatewaySectionUpdateRequest(section, form)
      );
      emit('saved', updated);
      emit('update:section', null);
      toast.success(t('gateway.toast.saveSuccess'));
    } catch (error: unknown) {
      submitError.value = error instanceof Error ? error.message : t('gateway.toast.saveFailed');
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }
</script>
