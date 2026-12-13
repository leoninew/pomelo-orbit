<template>
  <AppDialog
    :open="open"
    :title="isEdit ? t('route.editRoute') : t('route.addRoute')"
    width-class="w-[min(640px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <AppLoadingState v-if="loading" size="compact" />
    <p v-else-if="loadError" class="app-field-error" role="alert">{{ loadError }}</p>
    <form v-else class="space-y-4" novalidate @submit.prevent="submit('saveAndSync')">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />

      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-1.5">
          <label for="route-form-name" class="app-field-label block">
            {{ t('route.fields.name') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="route-form-name"
            v-model="form.name"
            type="text"
            maxlength="32"
            :class="errors.name ? 'app-input-error' : ''"
            :placeholder="t('route.hints.name')"
            :disabled="saving"
            :aria-invalid="errors.name ? 'true' : undefined"
            :aria-describedby="errors.name ? 'route-form-name-error' : undefined"
            @input="handleCodeInput(($event.target as HTMLInputElement).value)"
          />
          <p v-if="errors.name" id="route-form-name-error" class="app-field-error" role="alert">
            {{ errors.name }}
          </p>
        </div>

        <div class="space-y-1.5">
          <label for="route-form-protocol" class="app-field-label block">
            {{ t('route.fields.protocol') }}
          </label>
          <SelectControl
            id="route-form-protocol"
            :model-value="form.protocol"
            :options="protocolOptions"
            :disabled="saving"
            @update:model-value="updateProtocol"
          />
        </div>
      </div>

      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-1.5" :class="form.protocol === 'tcp' ? 'sm:col-span-2' : undefined">
          <label for="route-form-domain" class="app-field-label block">
            {{ t('route.fields.domain') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="route-form-domain"
            v-model="form.domain"
            type="text"
            placeholder="example.com"
            :class="errors.domain ? 'app-input-error' : ''"
            :disabled="saving"
            :aria-invalid="errors.domain ? 'true' : undefined"
            :aria-describedby="errors.domain ? 'route-form-domain-error' : undefined"
            @input="clearError('domain')"
          />
          <p v-if="errors.domain" id="route-form-domain-error" class="app-field-error" role="alert">
            {{ errors.domain }}
          </p>
        </div>

        <div v-if="form.protocol === 'http'" class="space-y-1.5">
          <label for="route-form-path-prefix" class="app-field-label block">
            {{ t('route.fields.pathPrefix') }}
          </label>
          <AppInput
            id="route-form-path-prefix"
            v-model="form.path_prefix"
            type="text"
            :placeholder="t('route.hints.pathPrefix')"
            :disabled="saving"
          />
        </div>
      </div>

      <template v-if="form.protocol === 'tcp'">
        <RouteManagedTargetSelect
          protocol="tcp"
          :services="targetServices"
          :service-id="form.service_id"
          :component-name="form.component_name"
          :endpoint-protocol="form.endpoint_protocol"
          :endpoint-container-port="form.endpoint_container_port"
          :listen-port="form.listen_port"
          :service-error="errors.service_id"
          :component-error="errors.component_name"
          :endpoint-error="errors.endpoint_protocol || errors.endpoint_container_port"
          :listen-port-error="errors.listen_port"
          :disabled="saving"
          @update:service-id="
            form.service_id = $event;
            clearManagedTargetErrors();
          "
          @update:component-name="
            form.component_name = $event;
            clearError('component_name');
          "
          @update:endpoint-protocol="
            form.endpoint_protocol = $event;
            clearError('endpoint_protocol');
          "
          @update:endpoint-container-port="
            form.endpoint_container_port = $event;
            clearError('endpoint_container_port');
          "
          @update:listen-port="
            form.listen_port = $event;
            clearError('listen_port');
          "
        />
      </template>

      <template v-if="form.protocol === 'http'">
        <RouteManagedTargetSelect
          v-if="!form.custom_target"
          protocol="http"
          :services="targetServices"
          :service-id="form.service_id"
          :component-name="form.component_name"
          :endpoint-protocol="form.endpoint_protocol"
          :endpoint-container-port="form.endpoint_container_port"
          :service-error="errors.service_id"
          :component-error="errors.component_name"
          :endpoint-error="errors.endpoint_protocol || errors.endpoint_container_port"
          :disabled="saving"
          @update:service-id="
            form.service_id = $event;
            clearManagedTargetErrors();
          "
          @update:component-name="
            form.component_name = $event;
            clearError('component_name');
          "
          @update:endpoint-protocol="
            form.endpoint_protocol = $event;
            clearError('endpoint_protocol');
          "
          @update:endpoint-container-port="
            form.endpoint_container_port = $event;
            clearError('endpoint_container_port');
          "
        />

        <label class="flex cursor-pointer items-center gap-3">
          <SwitchRoot
            :model-value="form.custom_target"
            class="app-switch-root"
            :disabled="saving"
            @update:model-value="setCustomTarget"
          >
            <SwitchThumb class="app-switch-thumb" />
          </SwitchRoot>
          <span class="text-sm text-foreground">{{ t('route.advancedCustomTarget') }}</span>
        </label>

        <div v-if="form.custom_target" class="space-y-1.5">
          <label for="route-form-target-url" class="app-field-label block">
            {{ t('route.fields.targetUrl') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="route-form-target-url"
            v-model="form.target_url"
            type="text"
            :class="errors.target_url ? 'app-input-error' : ''"
            :placeholder="t('route.hints.targetUrl')"
            :disabled="saving"
            :aria-invalid="errors.target_url ? 'true' : undefined"
            :aria-describedby="errors.target_url ? 'route-form-target-url-error' : undefined"
            @input="clearError('target_url')"
          />
          <p
            v-if="errors.target_url"
            id="route-form-target-url-error"
            class="app-field-error"
            role="alert"
          >
            {{ errors.target_url }}
          </p>
        </div>

        <div class="space-y-2 border-t border-border pt-4">
          <label for="route-form-https-mode" class="app-field-label block">
            {{ t('route.syncCertificateMode') }}
          </label>
          <SelectControl
            id="route-form-https-mode"
            :model-value="form.https_mode"
            :options="httpsOptions"
            :disabled="saving"
            :invalid="Boolean(errors.https_mode)"
            @update:model-value="updateHttpsMode"
          />
          <p v-if="errors.https_mode" class="app-field-error" role="alert">
            {{ errors.https_mode }}
          </p>
          <p v-else-if="acmeHint" class="app-field-hint">
            {{ acmeHint }}
          </p>

          <div v-if="form.https_mode === 'manual'" class="space-y-2 pt-1">
            <div class="flex flex-wrap items-center gap-3">
              <button
                type="button"
                class="app-button h-9 px-3"
                :disabled="saving"
                @click="fileInput?.click()"
              >
                <Upload class="size-4" />
                {{ t('route.selectPemFile') }}
              </button>
              <span class="text-sm text-muted-foreground">
                {{
                  pemFileName ||
                  t(
                    isEdit && originalHttpsMode === 'manual'
                      ? 'route.savedPemHint'
                      : 'route.pemFileHint'
                  )
                }}
              </span>
              <input
                ref="fileInput"
                type="file"
                accept=".pem"
                class="hidden"
                @change="selectFile"
              />
            </div>
            <p v-if="errors.pem_content" class="app-field-error" role="alert">
              {{ errors.pem_content }}
            </p>
            <p v-if="showManualDomainChangedWarning" class="app-field-warning" role="alert">
              {{ t('route.hints.manualDomainChanged') }}
            </p>
          </div>

          <div v-if="form.https_mode === 'mkcert'" class="space-y-2 pt-1">
            <p v-if="showMkcertDomainChangedHint" class="app-field-hint">
              {{ t('route.hints.mkcertDomainChanged') }}
            </p>
            <label v-else-if="canRegenerateMkcert" class="flex cursor-pointer items-center gap-2">
              <input
                v-model="form.regenerate_cert"
                type="checkbox"
                class="app-checkbox"
                :disabled="saving"
              />
              <span class="text-sm text-foreground">{{ t('route.regenerateCert') }}</span>
            </label>
          </div>

          <div
            v-if="showCertSummary && route?.cert_summary"
            class="space-y-2 rounded-md border border-border bg-muted/40 p-3 text-sm"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="font-medium text-foreground">{{ t('route.certSummary.title') }}</span>
              <div class="flex flex-wrap items-center gap-1.5">
                <AppBadge v-if="route.cert_summary.expired" variant="default" tone="error">
                  {{ t('route.certSummary.expired') }}
                </AppBadge>
                <AppBadge
                  v-if="!route.cert_summary.matches_domain"
                  variant="default"
                  tone="warning"
                >
                  {{ t('route.certSummary.domainMismatch') }}
                </AppBadge>
              </div>
            </div>
            <dl class="grid gap-1 text-sm sm:grid-cols-[auto_minmax(0,1fr)] sm:gap-x-4">
              <dt class="text-muted-foreground">{{ t('route.certSummary.dnsNames') }}</dt>
              <dd class="break-all text-foreground">
                {{ route.cert_summary.dns_names.join(', ') || '-' }}
              </dd>
              <dt class="text-muted-foreground">{{ t('route.certSummary.notAfter') }}</dt>
              <dd class="tabular-nums text-foreground">
                {{ formatTime(route.cert_summary.not_after) }}
              </dd>
            </dl>
          </div>
        </div>
      </template>

      <div class="border-t border-border pt-4">
        <label class="flex cursor-pointer items-center gap-3">
          <SwitchRoot
            :model-value="form.enabled"
            class="app-switch-root"
            :disabled="saving"
            @update:model-value="form.enabled = $event"
          >
            <SwitchThumb class="app-switch-thumb" />
          </SwitchRoot>
          <span class="text-sm text-foreground">{{ t('route.fields.enabledOnSave') }}</span>
        </label>
      </div>

      <p v-if="submitError" class="app-field-error" role="alert">
        {{ submitError }}
      </p>
    </form>

    <template #footer>
      <div class="flex flex-wrap items-center justify-end gap-2">
        <button type="button" class="app-button" :disabled="saving" @click="close">
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          class="app-button"
          :disabled="saving || loading || Boolean(loadError)"
          @click="submit('save')"
        >
          <LoaderCircle
            v-if="saving && submitAction === 'save'"
            class="size-4 animate-spin"
            aria-hidden="true"
          />
          {{ t('route.actions.save') }}
        </button>
        <button
          type="button"
          class="app-button-primary"
          :disabled="saving || loading || Boolean(loadError)"
          @click="submit('saveAndSync')"
        >
          <LoaderCircle
            v-if="saving && submitAction === 'saveAndSync'"
            class="size-4 animate-spin"
            aria-hidden="true"
          />
          {{ t('route.actions.saveAndSync') }}
        </button>
      </div>
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { LoaderCircle, Upload } from '@lucide/vue';
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { SwitchRoot, SwitchThumb } from 'reka-ui';
  import { routeApi } from '@/api/route/route';
  import { traefikRouteApi } from '@/api/route/traefik';
  import RouteManagedTargetSelect from '@/components/route/RouteManagedTargetSelect.vue';
  import {
    buildRouteCreatePayload,
    buildRouteUpdatePayload,
    canUseLetsEncryptDomain,
    deriveRouteHttpsMode,
    emptyRouteFormErrors,
    emptyRouteFormState,
    routeFormStateFromRoute,
    type RouteAcmeCapabilities,
    type RouteFormErrorKey,
    type RouteHttpsMode,
    validateRouteFormState,
  } from '@/components/route/routeForm';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import SelectControl, { type SelectOptionValue } from '@/components/ui/SelectControl.vue';
  import { useRouteTargetServices } from '@/composables/useRouteTargetServices';
  import { useToast } from '@/composables/useToast';
  import type { RouteResp } from '@/gen/proto/orbit/v1/route/route';
  import { useProjectStore } from '@/stores/project';
  import { formatTime } from '@/utils/time';
  import { domainAfterCodeChange, routeDomainSuffix } from '@/views/route/routeDomain';

  const props = defineProps<{
    open: boolean;
    route?: RouteResp;
  }>();

  const emit = defineEmits<{
    'update:open': [open: boolean];
    saved: [route: RouteResp, action: 'save' | 'saveAndSync'];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();
  const { services: targetServices, load: loadTargetServices } = useRouteTargetServices();

  const protocolOptions = [
    { value: 'http', label: 'HTTP' },
    { value: 'tcp', label: 'TCP' },
  ];

  const loading = ref(false);
  const loadError = ref('');
  const saving = ref(false);
  const submitAction = ref<'save' | 'saveAndSync'>('save');
  const submitError = ref('');
  const domainSuffix = ref('');
  const previousCode = ref('');
  const fileInput = ref<HTMLInputElement>();
  const pemFileName = ref('');
  let loadGeneration = 0;

  const acme = reactive<RouteAcmeCapabilities>({
    http01_available: false,
    dns01_available: false,
    acme_challenge_hint: '',
  });
  const form = reactive(emptyRouteFormState());
  const errors = reactive(emptyRouteFormErrors());

  const isEdit = computed(() => Boolean(props.route));
  const originalHttpsMode = computed<RouteHttpsMode>(() => deriveRouteHttpsMode(props.route));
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
    () => Boolean(props.route) && form.domain.trim() !== (props.route?.domain ?? '').trim()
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
      Boolean(props.route?.cert_summary) &&
      (form.https_mode === 'manual' || form.https_mode === 'mkcert') &&
      !form.pem_content
  );

  watch(
    () => [props.open, props.route] as const,
    ([open]) => {
      if (open) {
        void initializeDialog();
      } else {
        loadGeneration += 1;
        resetState();
      }
    },
    { immediate: true }
  );

  function resetState() {
    Object.assign(form, emptyRouteFormState());
    Object.assign(errors, emptyRouteFormErrors());
    acme.http01_available = false;
    acme.dns01_available = false;
    acme.acme_challenge_hint = '';
    domainSuffix.value = '';
    previousCode.value = '';
    pemFileName.value = '';
    submitError.value = '';
    loadError.value = '';
    loading.value = false;
    saving.value = false;
  }

  async function initializeDialog() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      loadError.value = t('route.toast.selectProjectRequired');
      return;
    }
    const current = ++loadGeneration;
    resetState();
    if (props.route) {
      Object.assign(form, routeFormStateFromRoute(props.route));
      previousCode.value = props.route.name;
    }
    loading.value = true;
    try {
      const [config] = await Promise.all([
        traefikRouteApi.getConfig(projectId),
        loadTargetServices(projectId),
      ]);
      if (current !== loadGeneration) {
        return;
      }
      domainSuffix.value = routeDomainSuffix(config.external_domain, config.internal_domain);
      acme.http01_available = config.http01_available;
      acme.dns01_available = config.dns01_available;
      acme.acme_challenge_hint = config.acme_challenge_hint;
    } catch (cause) {
      if (current === loadGeneration) {
        loadError.value = cause instanceof Error ? cause.message : t('route.toast.loadFailed');
      }
    } finally {
      if (current === loadGeneration) {
        loading.value = false;
      }
    }
  }

  function close() {
    if (!saving.value) {
      emit('update:open', false);
    }
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      close();
    }
  }

  function clearError(field: RouteFormErrorKey) {
    errors[field] = '';
  }

  function clearManagedTargetErrors() {
    errors.service_id = '';
    errors.component_name = '';
    errors.endpoint_protocol = '';
    errors.endpoint_container_port = '';
  }

  function handleCodeInput(code: string) {
    errors.name = '';
    form.domain = domainAfterCodeChange(previousCode.value, code, form.domain, domainSuffix.value);
    previousCode.value = code;
    errors.domain = '';
  }

  function updateProtocol(value: SelectOptionValue) {
    if (value !== 'http' && value !== 'tcp') {
      return;
    }
    form.protocol = value;
    form.service_id = '';
    form.component_name = '';
    form.endpoint_protocol = '';
    form.endpoint_container_port = undefined;
    clearManagedTargetErrors();
    errors.listen_port = '';
    errors.target_url = '';
    errors.https_mode = '';
    errors.pem_content = '';
    if (value === 'http') {
      form.path_prefix ||= '/';
      form.listen_port = undefined;
    } else {
      form.path_prefix = '';
      form.target_url = '';
      form.custom_target = false;
      form.https_mode = 'http';
      form.pem_content = '';
      form.regenerate_cert = false;
      pemFileName.value = '';
    }
  }

  function setCustomTarget(value: boolean) {
    form.custom_target = value;
    if (value) {
      form.service_id = '';
      form.component_name = '';
      form.endpoint_protocol = '';
      form.endpoint_container_port = undefined;
      form.target_url ||= 'http://';
      clearManagedTargetErrors();
    } else {
      form.target_url = '';
      errors.target_url = '';
    }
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

  function applyValidationErrors(): boolean {
    Object.assign(errors, emptyRouteFormErrors());
    const found = validateRouteFormState(form, {
      isEdit: isEdit.value,
      originalHttpsMode: originalHttpsMode.value,
      acme,
    });
    for (const [key, code] of Object.entries(found) as [RouteFormErrorKey, string][]) {
      errors[key] = t(`route.validation.${code}`);
    }
    return Object.keys(found).length === 0;
  }

  async function submit(action: 'save' | 'saveAndSync') {
    if (saving.value || loading.value || loadError.value) {
      return;
    }
    submitError.value = '';
    if (!applyValidationErrors()) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      submitError.value = t('route.toast.selectProjectRequired');
      return;
    }
    saving.value = true;
    submitAction.value = action;
    try {
      const savedRoute = props.route
        ? await routeApi.update(
            projectId,
            props.route.id,
            buildRouteUpdatePayload(form, {
              domain: props.route.domain,
              httpsMode: originalHttpsMode.value,
            })
          )
        : await routeApi.create(projectId, buildRouteCreatePayload(form));
      toast.success(t(props.route ? 'route.toast.updateSuccess' : 'route.toast.addSuccess'));
      emit('update:open', false);
      emit('saved', savedRoute, action);
    } catch (cause) {
      submitError.value =
        cause instanceof Error
          ? cause.message
          : t(props.route ? 'route.toast.updateFailed' : 'route.toast.addFailed');
    } finally {
      saving.value = false;
    }
  }
</script>
