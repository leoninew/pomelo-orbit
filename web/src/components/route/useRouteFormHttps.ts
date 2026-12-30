import { computed, ref, watch, type Ref } from 'vue';
import {
  canUseLetsEncryptDomain,
  type RouteAcmeCapabilities,
  type RouteFormErrorKey,
  type RouteFormState,
  type RouteHttpsMode,
} from '@/components/route/routeForm';
import type { SelectOptionValue } from '@/components/ui/SelectControl.vue';
import type { RouteResp } from '@/gen/proto/orbit/v1/route/route';

export interface UseRouteFormHttpsOptions {
  form: RouteFormState;
  errors: Record<RouteFormErrorKey, string>;
  acme: RouteAcmeCapabilities;
  loading: Ref<boolean>;
  isEdit: Ref<boolean>;
  originalHttpsMode: Ref<RouteHttpsMode>;
  getRoute: () => RouteResp | undefined;
  t: (key: string) => string;
}

export function useRouteFormHttps(options: UseRouteFormHttpsOptions) {
  const { form, errors, acme, loading, isEdit, originalHttpsMode, getRoute, t } = options;
  const pemFileName = ref('');

  const canUseLetsEncrypt = computed(() => canUseLetsEncryptDomain(form.domain));

  const httpsOptions = computed(() => [
    { value: 'http', label: 'HTTP' },
    {
      value: 'letsencrypt_http',
      label: "HTTPS · Let's Encrypt · HTTP-01",
      disabled: !canUseLetsEncrypt.value || !acme.http01_available,
    },
    {
      value: 'letsencrypt_dns',
      label: "HTTPS · Let's Encrypt · DNS-01",
      disabled: !canUseLetsEncrypt.value || !acme.dns01_available,
    },
    { value: 'mkcert', label: 'HTTPS · mkcert' },
    { value: 'manual', label: 'HTTPS · PEM' },
  ]);

  const acmeHint = computed(() => {
    if (acme.acme_challenge_hint) {
      return acme.acme_challenge_hint;
    }
    if (form.domain.trim() && !canUseLetsEncrypt.value) {
      return t('route.hints.letsEncryptPublicDomain');
    }
    return '';
  });

  const domainChanged = computed(
    () => Boolean(getRoute()) && form.domain.trim() !== (getRoute()?.domain ?? '').trim()
  );
  const showManualDomainChangedWarning = computed(
    () =>
      isEdit.value &&
      originalHttpsMode.value === 'manual' &&
      form.https_mode === 'manual' &&
      domainChanged.value &&
      !form.pem_content
  );
  const showMkcertDomainChangedHint = computed(
    () =>
      isEdit.value &&
      originalHttpsMode.value === 'mkcert' &&
      form.https_mode === 'mkcert' &&
      domainChanged.value
  );
  const canRegenerateMkcert = computed(
    () =>
      isEdit.value &&
      originalHttpsMode.value === 'mkcert' &&
      form.https_mode === 'mkcert' &&
      !domainChanged.value
  );
  const showCertSummary = computed(
    () =>
      isEdit.value &&
      Boolean(getRoute()?.cert_summary) &&
      (form.https_mode === 'manual' || form.https_mode === 'mkcert') &&
      !form.pem_content
  );

  function resetHttps() {
    pemFileName.value = '';
  }

  function updateHttpsMode(value: SelectOptionValue) {
    const option = httpsOptions.value.find((item) => item.value === value);
    if (!option || option.disabled) {
      return;
    }
    form.https_mode = value as RouteHttpsMode;
    form.pem_content = '';
    form.regenerate_cert = false;
    pemFileName.value = '';
    errors.https_mode = '';
    errors.pem_content = '';
  }

  watch([httpsOptions, () => form.https_mode, loading], ([optionsList, currentMode, isLoading]) => {
    if (isLoading || !currentMode.startsWith('letsencrypt_')) {
      return;
    }
    const currentOption = optionsList.find((item) => item.value === currentMode);
    if (!currentOption?.disabled) {
      return;
    }
    const fallback = optionsList.find((item) => !item.disabled);
    if (fallback) {
      updateHttpsMode(fallback.value);
    }
  });

  async function selectFile(event: Event) {
    const input = event.target as HTMLInputElement;
    const selectedFile = input.files?.[0];
    input.value = '';
    if (!selectedFile) {
      return;
    }
    try {
      form.pem_content = await selectedFile.text();
      pemFileName.value = selectedFile.name;
      errors.pem_content = '';
    } catch {
      form.pem_content = '';
      pemFileName.value = '';
      errors.pem_content = t('route.validation.pemReadFailed');
    }
  }

  return {
    pemFileName,
    httpsOptions,
    acmeHint,
    showManualDomainChangedWarning,
    showMkcertDomainChangedHint,
    canRegenerateMkcert,
    showCertSummary,
    resetHttps,
    updateHttpsMode,
    selectFile,
  };
}
