import { computed, onUnmounted, reactive, ref, watch } from 'vue';
import { routeApi } from '@/api/route/route';
import { traefikRouteApi } from '@/api/route/traefik';
import { domainAfterCodeChange, routeDomainSuffix } from '@/components/route/routeDomain';
import {
  buildRouteCreatePayload,
  buildRouteUpdatePayload,
  canStripRoutePrefix,
  deriveRouteHttpsMode,
  emptyRouteFormErrors,
  emptyRouteFormState,
  routeFormStateFromRoute,
  type RouteAcmeCapabilities,
  type RouteFormErrorKey,
  type RouteHttpsMode,
  validateRouteFormState,
} from '@/components/route/routeForm';
import { useRouteFormHttps } from '@/components/route/useRouteFormHttps';
import type { SelectOptionValue } from '@/components/ui/SelectControl.vue';
import { useRouteTargetServices } from '@/composables/useRouteTargetServices';
import type { useToast } from '@/composables/useToast';
import type { RouteResp } from '@/gen/proto/orbit/v1/route/route';
import type { useProjectStore } from '@/stores/project';

export interface UseRouteFormDialogOptions {
  open: () => boolean;
  route: () => RouteResp | undefined;
  projectStore: ReturnType<typeof useProjectStore>;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
  onUpdateOpen: (open: boolean) => void;
  onSaved: (route: RouteResp, action: 'save' | 'saveAndSync') => void;
}

export function useRouteFormDialog(options: UseRouteFormDialogOptions) {
  const { open: getOpen, route: getRoute, projectStore, t, toast, onUpdateOpen, onSaved } = options;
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
  let loadGeneration = 0;
  let active = true;

  onUnmounted(() => {
    active = false;
    loadGeneration += 1;
  });

  const acme = reactive<RouteAcmeCapabilities>({
    http01_available: false,
    dns01_available: false,
    acme_challenge_hint: '',
  });
  const form = reactive(emptyRouteFormState());
  const errors = reactive(emptyRouteFormErrors());

  const isEdit = computed(() => Boolean(getRoute()));
  const canStripPrefix = computed(() => canStripRoutePrefix(form.protocol, form.path_prefix));
  const originalHttpsMode = computed<RouteHttpsMode>(() => deriveRouteHttpsMode(getRoute()));

  const https = useRouteFormHttps({
    form,
    errors,
    acme,
    loading,
    isEdit,
    originalHttpsMode,
    getRoute,
    t,
  });

  function resetState() {
    Object.assign(form, emptyRouteFormState());
    Object.assign(errors, emptyRouteFormErrors());
    acme.http01_available = false;
    acme.dns01_available = false;
    acme.acme_challenge_hint = '';
    domainSuffix.value = '';
    previousCode.value = '';
    https.resetHttps();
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
    const currentRoute = getRoute();
    if (currentRoute) {
      Object.assign(form, routeFormStateFromRoute(currentRoute));
      previousCode.value = currentRoute.name;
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

  watch(canStripPrefix, (allowed) => {
    if (!allowed) {
      form.strip_prefix = false;
    }
  });

  watch(
    () => [getOpen(), getRoute()] as const,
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

  function close() {
    if (!saving.value) {
      onUpdateOpen(false);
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

  function handleListenPortUpdate(value: number | undefined) {
    if (form.protocol !== 'tcp') {
      return;
    }
    form.listen_port = value;
    clearError('listen_port');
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
      form.strip_prefix = false;
      form.target_url = '';
      form.custom_target = false;
      form.https_mode = 'http';
      form.pem_content = '';
      form.regenerate_cert = false;
      https.resetHttps();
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
    const submitGeneration = loadGeneration;
    const currentRoute = getRoute();
    const isCurrentSubmit = () =>
      active && submitGeneration === loadGeneration && projectStore.activeProjectId === projectId;
    try {
      const savedRoute = currentRoute
        ? await routeApi.update(
            projectId,
            currentRoute.id,
            buildRouteUpdatePayload(form, {
              domain: currentRoute.domain,
              httpsMode: originalHttpsMode.value,
            })
          )
        : await routeApi.create(projectId, buildRouteCreatePayload(form));
      if (!isCurrentSubmit()) {
        return;
      }
      toast.success(t(currentRoute ? 'route.toast.updateSuccess' : 'route.toast.addSuccess'));
      onUpdateOpen(false);
      onSaved(savedRoute, action);
    } catch (cause) {
      if (!isCurrentSubmit()) {
        return;
      }
      submitError.value =
        cause instanceof Error
          ? cause.message
          : t(currentRoute ? 'route.toast.updateFailed' : 'route.toast.addFailed');
    } finally {
      if (active && submitGeneration === loadGeneration) {
        saving.value = false;
      }
    }
  }

  return {
    targetServices,
    protocolOptions,
    loading,
    loadError,
    saving,
    submitAction,
    submitError,
    form,
    errors,
    isEdit,
    canStripPrefix,
    originalHttpsMode,
    pemFileName: https.pemFileName,
    httpsOptions: https.httpsOptions,
    acmeHint: https.acmeHint,
    showManualDomainChangedWarning: https.showManualDomainChangedWarning,
    showMkcertDomainChangedHint: https.showMkcertDomainChangedHint,
    canRegenerateMkcert: https.canRegenerateMkcert,
    showCertSummary: https.showCertSummary,
    close,
    handleOpenChange,
    clearError,
    clearManagedTargetErrors,
    handleListenPortUpdate,
    handleCodeInput,
    updateProtocol,
    setCustomTarget,
    updateHttpsMode: https.updateHttpsMode,
    selectFile: https.selectFile,
    submit,
  };
}
