<template>
  <div class="mx-auto max-w-6xl space-y-6">
    <div class="space-y-2">
      <DetailPageHeader :items="[]" :title="t('project.initialization.title')" />
      <p class="max-w-3xl text-sm text-muted-foreground">
        {{ t('project.initialization.description') }}
      </p>
    </div>

    <AppLoadingState v-if="loading && !status" size="section" />
    <section v-else-if="loadError" class="app-surface space-y-4 p-6" aria-live="polite">
      <p class="text-sm text-destructive" role="alert">{{ loadError }}</p>
      <button type="button" class="app-button" @click="reloadStatus">
        {{ t('common.retry') }}
      </button>
    </section>

    <section v-else-if="status" class="grid items-start gap-6 lg:grid-cols-[15rem_minmax(0,1fr)]">
      <aside class="app-surface p-4 lg:sticky lg:top-6">
        <StepperRoot
          :model-value="selectedStep"
          orientation="vertical"
          :linear="false"
          class="space-y-1"
          :aria-label="t('project.initialization.title')"
          @update:model-value="handleStepChange"
        >
          <StepperItem
            v-for="item in stepItems"
            :key="item.key"
            v-slot="{ state }"
            :step="item.step"
            :completed="
              item.key === 'probe' ? probeStatus === 'succeeded' : item.step < progressStep
            "
            :disabled="isStepDisabled(item.step)"
            class="group"
          >
            <div class="flex min-w-0 items-start gap-3">
              <StepperTrigger
                class="mt-0.5 inline-flex size-9 shrink-0 items-center justify-center rounded-full border text-sm font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:cursor-not-allowed"
                :class="[
                  state === 'active'
                    ? 'border-primary bg-primary text-primary-foreground'
                    : state === 'completed'
                      ? 'border-[var(--workspace-brand-border)] bg-[var(--workspace-brand-soft)] text-[var(--workspace-brand-ink)]'
                      : 'border-border bg-background text-muted-foreground',
                  isStepDisabled(item.step) ? 'opacity-60' : 'hover:border-primary/60',
                ]"
              >
                <StepperIndicator class="inline-flex size-4 items-center justify-center">
                  <Check v-if="state === 'completed'" class="size-4" aria-hidden="true" />
                  <span v-else>{{ item.step }}</span>
                </StepperIndicator>
              </StepperTrigger>
              <div class="min-w-0 pt-0.5">
                <StepperTitle
                  class="block text-sm font-medium text-foreground transition-colors group-data-[disabled]:text-muted-foreground"
                >
                  {{ item.title }}
                </StepperTitle>
                <StepperDescription class="mt-1 block text-sm text-muted-foreground">
                  {{ item.hint }}
                </StepperDescription>
              </div>
            </div>
            <StepperSeparator
              v-if="item.step < stepItems.length"
              class="my-2 ml-[1.125rem] h-7 w-px"
              :class="item.step < progressStep ? 'bg-primary' : 'bg-border'"
            />
          </StepperItem>
        </StepperRoot>
      </aside>

      <div class="app-surface min-w-0">
        <div class="space-y-6 p-5 sm:p-6">
          <form
            v-if="currentStep === 'environment'"
            class="space-y-4"
            novalidate
            @submit.prevent="saveEnvironment"
          >
            <EnvironmentTargetFields
              :model-value="environmentForm"
              :errors="environmentErrors"
              :disabled="operating"
              :local-workspace-root="localWorkspaceRoot"
              :local-display="localDisplay"
              id-prefix="initialization"
            />

            <hr class="border-border" />
            <p v-if="environmentSubmitError" class="app-field-error" role="alert">
              {{ environmentSubmitError }}
            </p>
            <div class="flex flex-wrap justify-end gap-2">
              <button
                v-if="isRemoteSSH"
                type="button"
                class="app-button"
                :disabled="operating || loadingSshCommand"
                :aria-busy="loadingSshCommand"
                @click="openSshCommand"
              >
                <LoaderCircle
                  v-if="loadingSshCommand"
                  class="size-4 animate-spin"
                  aria-hidden="true"
                />
                {{ t('project.initialization.sshCommand') }}
              </button>
              <button
                type="submit"
                class="app-button-primary"
                :disabled="operating || loadingSshCommand"
                :aria-busy="activeOperation === 'saving'"
              >
                <LoaderCircle
                  v-if="activeOperation === 'saving'"
                  class="size-4 animate-spin"
                  aria-hidden="true"
                />
                {{ t('project.initialization.next') }}
                <ArrowRight v-if="activeOperation !== 'saving'" class="size-4" aria-hidden="true" />
              </button>
            </div>
          </form>

          <InitializationStepProbe
            v-else-if="currentStep === 'probe'"
            :target-type="environmentForm.targetType"
            :platform="environmentForm.platform"
            :probe-status="probeStatus"
            :probe-diagnostic="probeDiagnostic"
            :probe-last-run="probeLastRun"
            :environment-submit-error="environmentSubmitError"
            :operating="operating"
            :is-probing="activeOperation === 'probing'"
            :ci-return-to="ciReturnTo"
            :can-continue-to-gateway="canContinueToGateway"
            @probe="probeEnvironment"
            @continue-ci="navigateToCiReturn"
            @next="selectStep(3)"
          />

          <InitializationStepGateway
            v-else
            :form="gatewayForm"
            :errors="gatewayErrors"
            :operating="operating"
            :creating="activeOperation === 'creating'"
            :submit-error="gatewaySubmitError"
            :show-continue-ci="Boolean(ciReturnTo && status.status === 'needs_gateway')"
            @update-field="updateGatewayField"
            @acme-profile-change="handleAcmeProfileChange"
            @back="selectStep(selectedStep - 1)"
            @continue-ci="navigateToCiReturn"
            @submit="createGateway"
          />
        </div>
      </div>
    </section>

    <SshInitializationCommandDialog
      v-model:open="showSshCommandDialog"
      :command="sshCommand"
      :loading="loadingSshCommand"
      :error="sshCommandError"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowRight, Check, LoaderCircle } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import {
    StepperDescription,
    StepperIndicator,
    StepperItem,
    StepperRoot,
    StepperSeparator,
    StepperTitle,
    StepperTrigger,
  } from 'reka-ui';
  import { projectApi } from '@/api/project/project';
  import EnvironmentTargetFields from '@/components/environment/EnvironmentTargetFields.vue';
  import { findActiveEnvironmentAccess } from '@/components/environment/environmentAccessGuards';
  import {
    emptyEnvironmentForm,
    emptyEnvironmentFormErrors,
    environmentFormDirty,
    hasFormErrors,
    hydrateEnvironmentForm,
    initializationEnvironmentRequestFromForm,
    validateEnvironmentForm,
  } from '@/components/environment/environmentForm';
  import { buildSshInitializationCommand } from '@/components/environment/sshInitCommand';
  import {
    emptyGatewayConfigForm,
    gatewayConfigFormFromDefaults,
    gatewayInitializeRequestFromForm,
    normalizeGatewayAcmeProfile,
    validateGatewayConfigForm,
    type GatewayConfigForm,
    type GatewayConfigFormErrors,
  } from '@/components/gateway/gatewayConfigForm';
  import SshInitializationCommandDialog from '@/components/project/SshInitializationCommandDialog.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import {
    defaultReadyRedirect,
    resolveInitializationCompletionRedirect,
  } from '@/router/projectReadiness';
  import { useProjectStore } from '@/stores/project';
  import {
    READY_INITIALIZATION_STATUS,
    useProjectInitializationStore,
  } from '@/stores/projectInitialization';
  import { ApiError } from '@/utils/request';
  import InitializationStepGateway from './components/InitializationStepGateway.vue';
  import InitializationStepProbe from './components/InitializationStepProbe.vue';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const initializationStore = useProjectInitializationStore();
  const { loading: operating, execute: executeOperation } = useStatusAsync();

  let active = true;
  let loadRequestSeq = 0;
  let sshRequestSeq = 0;
  let opRequestSeq = 0;
  let projectNameRequestSeq = 0;

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
    sshRequestSeq += 1;
    opRequestSeq += 1;
    projectNameRequestSeq += 1;
  });

  const activeOperation = ref<'idle' | 'saving' | 'probing' | 'creating'>('idle');
  const loadError = ref('');
  const environmentSubmitError = ref('');
  const gatewaySubmitError = ref('');
  const gatewayHydrated = ref(false);
  const resolvedProjectName = ref<string | null>(null);
  const loadingSshCommand = ref(false);
  const showSshCommandDialog = ref(false);
  const sshCommand = ref('');
  const sshCommandError = ref('');
  const environmentForm = reactive(emptyEnvironmentForm());
  const environmentErrors = reactive(emptyEnvironmentFormErrors());
  const gatewayForm = reactive<GatewayConfigForm>(emptyGatewayConfigForm());
  const gatewayErrors = reactive<GatewayConfigFormErrors>({});

  function routeProjectId(): string {
    const value = route.params.id;
    return (Array.isArray(value) ? value[0] : value)?.trim() ?? '';
  }

  const currentProjectId = computed(() => routeProjectId());
  const status = computed(() => initializationStore.statusFor(currentProjectId.value));
  const ciReturnTo = computed(() => {
    if (route.query.purpose !== 'ci') {
      return '';
    }
    const target = resolveInitializationCompletionRedirect(
      currentProjectId.value,
      route.query.returnTo
    );
    return target === defaultReadyRedirect(currentProjectId.value) ? '' : target;
  });
  const loading = computed(() => initializationStore.loading);
  const localWorkspaceRoot = computed(() => status.value?.defaults?.local_workspace_root || '');
  const isRemoteSSH = computed(() => environmentForm.targetType === 'ssh');
  const localDisplay = computed(() => {
    const defaults = status.value?.defaults;
    if (!defaults) {
      return status.value?.environment?.local_display;
    }
    return {
      node_id: defaults.local_node_id || '',
      platform: defaults.local_platform || '',
      host: defaults.local_host || '',
      username: defaults.local_username || '',
    };
  });
  const stepItems = computed(() => [
    {
      step: 1,
      key: 'environment',
      title: t('project.initialization.steps.environment'),
      hint: t('project.initialization.steps.environmentHint'),
    },
    {
      step: 2,
      key: 'probe',
      title: t('project.initialization.steps.probe'),
      hint: t('project.initialization.steps.probeHint'),
    },
    {
      step: 3,
      key: 'gateway',
      title: t('project.initialization.steps.gateway'),
      hint: t('project.initialization.steps.gatewayHint'),
    },
  ]);
  const progressStep = computed(() => stepFromStatus(status.value?.status));
  const selectedStep = ref(1);
  const currentStep = computed(() => stepItems.value[selectedStep.value - 1]?.key || 'environment');
  const environmentHasUnsavedChanges = computed(() =>
    Boolean(
      status.value?.environment && environmentFormDirty(environmentForm, status.value.environment)
    )
  );
  const activeAccess = computed(() => findActiveEnvironmentAccess(status.value?.environment));
  const probeStatus = computed(() => {
    const access = activeAccess.value;
    if (!access || access.last_probe_revision !== access.revision) {
      return '';
    }
    return access.last_probe_status || '';
  });
  const probeDiagnostic = computed(() => activeAccess.value?.last_probe_diagnostic || '');
  const probeLastRun = computed(() => activeAccess.value?.last_probe_at);
  const canContinueToGateway = computed(
    () => status.value?.status === 'needs_gateway' && !environmentHasUnsavedChanges.value
  );

  function isCurrentProject(projectId: string): boolean {
    return active && currentProjectId.value === projectId;
  }

  function isStepDisabled(step: number): boolean {
    return (
      operating.value ||
      step > progressStep.value ||
      (step === 3 && environmentHasUnsavedChanges.value)
    );
  }

  function stepFromStatus(value?: string): number {
    if (value === 'needs_gateway' || value === READY_INITIALIZATION_STATUS) {
      return 3;
    }
    return 1;
  }

  function replaceGatewayErrors(next: GatewayConfigFormErrors) {
    for (const field of Object.keys(gatewayErrors)) {
      delete gatewayErrors[field];
    }
    Object.assign(gatewayErrors, next);
  }

  function resetWorkspace() {
    loadRequestSeq += 1;
    sshRequestSeq += 1;
    opRequestSeq += 1;
    projectNameRequestSeq += 1;
    activeOperation.value = 'idle';
    loadError.value = '';
    environmentSubmitError.value = '';
    gatewaySubmitError.value = '';
    gatewayHydrated.value = false;
    resolvedProjectName.value = null;
    selectedStep.value = 1;
    Object.assign(environmentForm, emptyEnvironmentForm());
    Object.assign(environmentErrors, emptyEnvironmentFormErrors());
    Object.assign(gatewayForm, emptyGatewayConfigForm());
    replaceGatewayErrors({});
    showSshCommandDialog.value = false;
    sshCommand.value = '';
    sshCommandError.value = '';
    loadingSshCommand.value = false;
  }

  function knownProjectName(projectId: string): string | null {
    const matched = projectStore.projects.find((item) => item.id === projectId);
    if (matched?.name) {
      return matched.name;
    }
    if (projectStore.activeProjectId === projectId && projectStore.activeProjectName) {
      return projectStore.activeProjectName;
    }
    return resolvedProjectName.value;
  }

  async function resolveProjectName(projectId: string): Promise<string | null> {
    const existing = knownProjectName(projectId);
    if (existing) {
      return existing;
    }
    const seq = ++projectNameRequestSeq;
    try {
      const project = await projectApi.get(projectId);
      if (!isCurrentProject(projectId) || seq !== projectNameRequestSeq) {
        return null;
      }
      resolvedProjectName.value = project.name;
      return project.name;
    } catch {
      return null;
    }
  }

  function openProject(id: string) {
    const projectId = id.trim();
    if (!projectId) {
      void router.replace({ name: 'Projects' });
      return;
    }
    resetWorkspace();
    projectStore.setActiveProject(projectId);
    if (!knownProjectName(projectId)) {
      void resolveProjectName(projectId);
    }
    void loadStatus(projectId);
  }

  function selectStep(step: number) {
    if (operating.value || step < 1 || isStepDisabled(step)) {
      return;
    }
    selectedStep.value = step;
  }

  function handleStepChange(step: number | undefined) {
    if (step !== undefined) {
      selectStep(step);
    }
  }

  function navigateToCiReturn() {
    if (ciReturnTo.value) {
      void router.push(ciReturnTo.value);
    }
  }

  async function loadStatus(id: string, force = false) {
    const seq = ++loadRequestSeq;
    loadError.value = '';
    try {
      const view = force
        ? await initializationStore.fetchStatus(id)
        : await initializationStore.ensureStatus(id);
      if (!isCurrentProject(id) || seq !== loadRequestSeq) {
        return;
      }
      hydrate(view);
      if (view.status === READY_INITIALIZATION_STATUS) {
        await router.replace(resolveInitializationCompletionRedirect(id, route.query.returnTo));
      }
    } catch (error: unknown) {
      if (!isCurrentProject(id) || seq !== loadRequestSeq) {
        return;
      }
      if (error instanceof ApiError && error.code === 'not_found') {
        await router.replace({ name: 'Projects' });
        return;
      }
      loadError.value =
        error instanceof Error ? error.message : t('project.initialization.loadFailed');
    }
  }

  function reloadStatus() {
    const projectId = currentProjectId.value;
    if (projectId) {
      void loadStatus(projectId, true);
    }
  }

  function hydrate(view: NonNullable<typeof status.value>) {
    if (!view) {
      return;
    }
    Object.assign(
      environmentForm,
      hydrateEnvironmentForm(
        view.environment,
        view.defaults?.local_workspace_root || '',
        view.defaults
          ? {
              node_id: view.defaults.local_node_id || '',
              platform: view.defaults.local_platform || '',
              host: view.defaults.local_host || '',
              username: view.defaults.local_username || '',
            }
          : view.environment?.local_display
      )
    );
    if (!gatewayHydrated.value && view.defaults) {
      Object.assign(gatewayForm, gatewayConfigFormFromDefaults(view.defaults));
      gatewayHydrated.value = true;
    }
    selectedStep.value = stepFromStatus(view.status);
  }

  function validateEnvironment(): boolean {
    Object.assign(
      environmentErrors,
      validateEnvironmentForm(environmentForm, {
        host: t('project.environment.validation.host'),
        port: t('project.environment.validation.port'),
        username: t('project.environment.validation.username'),
        workspaceRoot: t('project.environment.validation.workspaceRoot'),
      })
    );
    return !hasFormErrors(environmentErrors);
  }

  async function openSshCommand() {
    if (operating.value || loadingSshCommand.value) {
      return;
    }
    sshCommandError.value = '';
    const projectId = currentProjectId.value;
    if (!projectId || !isRemoteSSH.value) {
      return;
    }
    if (!validateEnvironment()) {
      return;
    }
    const seq = ++sshRequestSeq;
    showSshCommandDialog.value = true;
    loadingSshCommand.value = true;
    sshCommand.value = '';
    try {
      const [result, projectName] = await Promise.all([
        initializationStore.prepareSSHEnvironment(
          projectId,
          initializationEnvironmentRequestFromForm(environmentForm)
        ),
        resolveProjectName(projectId),
      ]);
      if (!isCurrentProject(projectId) || seq !== sshRequestSeq) {
        return;
      }
      if (!result.status?.environment || !result.public_key) {
        throw new Error(t('project.initialization.sshCommandFailed'));
      }
      hydrate(result.status);
      if (findActiveEnvironmentAccess(result.status.environment)?.target_may_be_shared) {
        toast.warning(t('project.environment.targetMayBeSharedWarning'), 8000);
      }
      selectedStep.value = 1;
      const built = buildSshInitializationCommand({
        platform: environmentForm.platform,
        host: environmentForm.host,
        port: environmentForm.port,
        username: environmentForm.username,
        workspaceRoot: environmentForm.workspaceRoot,
        publicKey: result.public_key,
        keyCreatedAt: result.key_created_at,
        site: window.location.origin,
        sourceHost: result.source_host,
        projectName,
        projectId,
        environmentId: result.status.environment.id,
      });
      if (!built.ok) {
        throw new Error(t('project.initialization.sshCommandMetadataMissing'));
      }
      sshCommand.value = built.command;
    } catch (error: unknown) {
      if (!isCurrentProject(projectId) || seq !== sshRequestSeq) {
        return;
      }
      sshCommandError.value =
        error instanceof Error ? error.message : t('project.initialization.sshCommandFailed');
    } finally {
      if (isCurrentProject(projectId) && seq === sshRequestSeq) {
        loadingSshCommand.value = false;
      }
    }
  }

  async function saveEnvironment(): Promise<boolean> {
    if (operating.value) {
      return false;
    }
    environmentSubmitError.value = '';
    if (!validateEnvironment()) {
      return false;
    }
    const id = currentProjectId.value;
    if (!id) {
      return false;
    }
    const seq = ++opRequestSeq;
    activeOperation.value = 'saving';
    let saved = false;
    try {
      await executeOperation(async () => {
        const view = await initializationStore.saveEnvironment(
          id,
          initializationEnvironmentRequestFromForm(environmentForm)
        );
        if (!isCurrentProject(id) || seq !== opRequestSeq) {
          return;
        }
        hydrate(view);
        selectedStep.value = 2;
        if (findActiveEnvironmentAccess(view.environment)?.target_may_be_shared) {
          toast.warning(t('project.environment.targetMayBeSharedWarning'), 8000);
        } else {
          toast.success(t('project.initialization.saved'));
        }
        saved = true;
      });
    } catch (error: unknown) {
      if (isCurrentProject(id) && seq === opRequestSeq) {
        environmentSubmitError.value =
          error instanceof Error ? error.message : t('project.initialization.saveFailed');
      }
    } finally {
      if (isCurrentProject(id) && seq === opRequestSeq) {
        activeOperation.value = 'idle';
      }
    }
    return saved;
  }

  async function probeEnvironment() {
    if (operating.value) {
      return;
    }
    environmentSubmitError.value = '';
    const id = currentProjectId.value;
    if (!id) {
      return;
    }
    if (environmentFormDirty(environmentForm, status.value?.environment)) {
      const saved = await saveEnvironment();
      if (!saved || !isCurrentProject(id)) {
        return;
      }
    }
    const seq = ++opRequestSeq;
    activeOperation.value = 'probing';
    try {
      await executeOperation(async () => {
        const view = await initializationStore.probeEnvironment(id);
        if (!isCurrentProject(id) || seq !== opRequestSeq) {
          return;
        }
        hydrate(view);
        selectedStep.value = 2;
        const probed = findActiveEnvironmentAccess(view.environment);
        if (probed?.last_probe_status === 'succeeded') {
          toast.success(t('project.initialization.probeSucceeded'));
        } else {
          toast.error(probed?.last_probe_diagnostic || t('project.initialization.probeFailed'));
        }
      });
    } catch (error: unknown) {
      if (isCurrentProject(id) && seq === opRequestSeq) {
        environmentSubmitError.value =
          error instanceof Error ? error.message : t('project.initialization.probeFailed');
      }
    } finally {
      if (isCurrentProject(id) && seq === opRequestSeq) {
        activeOperation.value = 'idle';
      }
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
    const errors = validateGatewayConfigForm(gatewayForm, 'initialize');
    replaceGatewayErrors(errors);
    if (Object.keys(errors).length > 0) {
      return;
    }
    const id = currentProjectId.value;
    if (!id) {
      return;
    }
    const seq = ++opRequestSeq;
    activeOperation.value = 'creating';
    try {
      await executeOperation(async () => {
        const latest = await initializationStore.fetchStatus(id);
        if (!isCurrentProject(id) || seq !== opRequestSeq) {
          return;
        }
        if (latest.status !== 'needs_gateway') {
          hydrate(latest);
          if (latest.status === READY_INITIALIZATION_STATUS) {
            await router.replace(resolveInitializationCompletionRedirect(id, route.query.returnTo));
          }
          return;
        }
        const view = await initializationStore.createGateway(
          id,
          gatewayInitializeRequestFromForm(gatewayForm)
        );
        if (!isCurrentProject(id) || seq !== opRequestSeq) {
          return;
        }
        hydrate(view);
        toast.success(t('project.initialization.created'));
        await router.replace(resolveInitializationCompletionRedirect(id, route.query.returnTo));
      });
    } catch (error: unknown) {
      if (isCurrentProject(id) && seq === opRequestSeq) {
        gatewaySubmitError.value =
          error instanceof Error ? error.message : t('project.initialization.createFailed');
      }
    } finally {
      if (isCurrentProject(id) && seq === opRequestSeq) {
        activeOperation.value = 'idle';
      }
    }
  }

  watch(
    currentProjectId,
    (id) => {
      openProject(id);
    },
    { immediate: true }
  );
</script>
