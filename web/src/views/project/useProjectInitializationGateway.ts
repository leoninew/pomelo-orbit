import { computed, reactive, ref, type Ref } from 'vue';
import type { Router } from 'vue-router';
import {
  emptyGatewayConfigForm,
  gatewayConfigFormFromDefaults,
  gatewayInitializeRequestFromForm,
  normalizeGatewayAcmeProfile,
  validateGatewayConfigForm,
  type GatewayConfigForm,
  type GatewayConfigFormErrors,
} from '@/components/gateway/gatewayConfigForm';
import type { useToast } from '@/composables/useToast';
import type { ProjectInitializationStatusResp } from '@/gen/proto/orbit/v1/project_initialization/project_initialization';
import { resolveInitializationCompletionRedirect } from '@/router/projectReadiness';
import {
  READY_INITIALIZATION_STATUS,
  type useProjectInitializationStore,
} from '@/stores/projectInitialization';

export interface UseProjectInitializationGatewayOptions {
  currentProjectId: Ref<string>;
  returnTo: () => unknown;
  hasDefaultDnsApiToken: Ref<boolean>;
  operating: Ref<boolean>;
  activeOperation: Ref<'idle' | 'saving' | 'probing' | 'creating'>;
  executeOperation: <T>(task: () => Promise<T>) => Promise<T>;
  nextOpSeq: () => number;
  isCurrentOp: (projectId: string, seq: number) => boolean;
  hydrate: (view: ProjectInitializationStatusResp) => void;
  initializationStore: ReturnType<typeof useProjectInitializationStore>;
  router: Router;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function useProjectInitializationGateway(options: UseProjectInitializationGatewayOptions) {
  const {
    currentProjectId,
    returnTo,
    hasDefaultDnsApiToken,
    operating,
    activeOperation,
    executeOperation,
    nextOpSeq,
    isCurrentOp,
    hydrate,
    initializationStore,
    router,
    t,
    toast,
  } = options;

  const gatewaySubmitError = ref('');
  const gatewayHydrated = ref(false);
  const gatewayForm = reactive<GatewayConfigForm>(emptyGatewayConfigForm());
  const gatewayErrors = reactive<GatewayConfigFormErrors>({});

  function replaceGatewayErrors(next: GatewayConfigFormErrors) {
    for (const field of Object.keys(gatewayErrors)) {
      delete gatewayErrors[field];
    }
    Object.assign(gatewayErrors, next);
  }

  function resetGateway() {
    gatewaySubmitError.value = '';
    gatewayHydrated.value = false;
    Object.assign(gatewayForm, emptyGatewayConfigForm());
    replaceGatewayErrors({});
  }

  function hydrateGateway(defaults?: ProjectInitializationStatusResp['defaults']) {
    if (!gatewayHydrated.value && defaults) {
      Object.assign(gatewayForm, gatewayConfigFormFromDefaults(defaults));
      gatewayHydrated.value = true;
    }
  }

  function updateGatewayField(field: keyof GatewayConfigForm, value: string) {
    if (field === 'acme_profile') {
      gatewayForm.acme_profile = normalizeGatewayAcmeProfile(value);
    } else {
      gatewayForm[field] = value;
    }
    delete gatewayErrors[String(field)];
  }

  function handleAcmeProfileChange(value: string) {
    gatewayForm.acme_profile = normalizeGatewayAcmeProfile(value);
    delete gatewayErrors.acme_profile;
    delete gatewayErrors.acme_email;
    delete gatewayErrors.dns_api_token;
    delete gatewayErrors.tls_mode;
  }

  async function createGateway() {
    if (operating.value) {
      return;
    }
    gatewaySubmitError.value = '';
    const errors = validateGatewayConfigForm(gatewayForm, 'initialize', {
      hasStoredDnsApiToken: hasDefaultDnsApiToken.value,
    });
    replaceGatewayErrors(errors);
    if (Object.keys(errors).length > 0) {
      return;
    }
    const id = currentProjectId.value;
    if (!id) {
      return;
    }
    const seq = nextOpSeq();
    activeOperation.value = 'creating';
    try {
      await executeOperation(async () => {
        const latest = await initializationStore.fetchStatus(id);
        if (!isCurrentOp(id, seq)) {
          return;
        }
        if (latest.status !== 'needs_gateway') {
          hydrate(latest);
          if (latest.status === READY_INITIALIZATION_STATUS) {
            await router.replace(resolveInitializationCompletionRedirect(id, returnTo()));
          }
          return;
        }
        const view = await initializationStore.createGateway(
          id,
          gatewayInitializeRequestFromForm(gatewayForm, hasDefaultDnsApiToken.value)
        );
        if (!isCurrentOp(id, seq)) {
          return;
        }
        hydrate(view);
        toast.success(t('project.initialization.created'));
        await router.replace(resolveInitializationCompletionRedirect(id, returnTo()));
      });
    } catch (error: unknown) {
      if (isCurrentOp(id, seq)) {
        gatewaySubmitError.value =
          error instanceof Error ? error.message : t('project.initialization.createFailed');
      }
    } finally {
      if (isCurrentOp(id, seq)) {
        activeOperation.value = 'idle';
      }
    }
  }

  return {
    gatewayForm,
    gatewayErrors,
    gatewaySubmitError,
    resetGateway,
    hydrateGateway,
    updateGatewayField,
    handleAcmeProfileChange,
    createGateway,
    hasDefaultDnsApiToken: computed(() => hasDefaultDnsApiToken.value),
  };
}
