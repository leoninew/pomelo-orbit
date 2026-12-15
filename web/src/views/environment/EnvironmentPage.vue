<template>
  <div class="space-y-4">
    <div class="app-toolbar-simple">
      <DetailPageHeader :items="[]" :title="t('project.environment.title')" />
      <div
        v-if="!loading && !loadError && projectStore.activeProjectId && environment"
        class="flex flex-wrap items-center gap-3"
      >
        <button
          v-if="activeAccess?.target_type === 'ssh'"
          type="button"
          class="app-button px-4"
          :disabled="operating"
          @click="openSshCommand(activeAccess)"
        >
          <KeyRound class="size-4" aria-hidden="true" />
          {{ t('project.initialization.sshCommand') }}
        </button>
        <AppTooltip
          :content="
            !activeAccess ? t('project.environment.terminalRequiresActiveAccess') : undefined
          "
        >
          <span :tabindex="!activeAccess ? 0 : undefined">
            <button
              type="button"
              class="app-button-primary px-5"
              :disabled="!activeAccess"
              @click="showTerminal = true"
            >
              <SquareTerminal class="size-4" aria-hidden="true" />
              {{ t('project.environment.terminal.title') }}
            </button>
          </span>
        </AppTooltip>
      </div>
    </div>

    <AppLoadingState v-if="loading" size="section" />
    <AppEmptyState v-else-if="!projectStore.activeProjectId" />
    <p v-else-if="loadError" class="py-4 text-sm text-destructive">{{ loadError }}</p>

    <template v-else-if="environment">
      <DetailInfoCard
        :title="t('project.environment.sections.basicInfo')"
        editable
        :disabled="operating"
        @edit="openEditBaseDialog"
      >
        <dl class="app-detail-info-grid">
          <div class="flex gap-2">
            <dt>{{ t('project.environment.platform') }}</dt>
            <dd class="text-foreground">
              {{ t(`project.environment.platforms.${environment.platform}`) }}
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('project.environment.currentNode') }}</dt>
            <dd class="min-w-0 break-all text-foreground">
              {{ environment.current_node_id || t('common.notSet') }}
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('project.environment.activeAccess') }}</dt>
            <dd class="min-w-0 break-all">
              <span v-if="activeAccess" class="text-foreground">{{ activeAccess.name }}</span>
              <span v-else class="text-muted-foreground">{{ t('common.notSet') }}</span>
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('project.environment.gateway') }}</dt>
            <dd class="text-foreground">
              <router-link v-if="environment.gateway_application_id" to="/gateway" class="app-link">
                {{ t('project.environment.openGateway') }}
              </router-link>
              <span v-else class="text-muted-foreground">{{ t('common.notSet') }}</span>
            </dd>
          </div>
          <div class="flex gap-2 sm:col-span-2">
            <dt>{{ t('project.environment.workspaceRoot') }}</dt>
            <dd class="min-w-0 break-all text-foreground">
              {{ environment.workspace_root || t('common.notSet') }}
            </dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard :title="t('project.environment.sections.accesses')">
        <template #actions>
          <button
            type="button"
            class="app-button-primary h-9 px-3"
            :disabled="operating"
            @click="openCreateAccessDialog"
          >
            <Plus class="size-4" aria-hidden="true" />
            {{ t('common.add') }}
          </button>
        </template>
        <EnvironmentAccessTable
          :environment="environment"
          :busy="operating"
          :probing-access-id="probingAccessId"
          @activate="activateAccess"
          @probe="probeAccess"
          @ssh-command="openSshCommand"
          @edit="openEditAccessDialog"
          @delete="confirmDeleteAccess"
        />
      </DetailInfoCard>

      <DetailInfoCard :title="t('project.environment.sections.readiness')">
        <template v-if="activeAccess" #actions>
          <button
            type="button"
            class="app-button h-9 px-3"
            :disabled="operating || !canProbeActiveAccess"
            :aria-busy="probingAccessId === activeAccess.id"
            @click="probeAccess(activeAccess)"
          >
            <RefreshCw
              class="size-4"
              :class="{ 'animate-spin': probingAccessId === activeAccess.id }"
              aria-hidden="true"
            />
            {{
              probingAccessId === activeAccess.id
                ? t('project.environment.probing')
                : t('project.environment.probe')
            }}
          </button>
        </template>
        <AppEmptyState
          v-if="!activeAccess"
          size="compact"
          :message="t('project.environment.noActiveAccess')"
        />
        <dl v-else class="app-detail-info-grid">
          <div class="flex gap-2">
            <dt>{{ t('project.environment.activeAccess') }}</dt>
            <dd class="min-w-0 break-all text-foreground">
              {{ activeAccess.name }} ·
              {{ t(`project.environment.targetTypes.${activeAccess.target_type}`) }}
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('project.environment.lastProbeStatus') }}</dt>
            <dd class="flex flex-wrap items-center gap-2">
              <AppBadge
                v-if="activeAccess.last_probe_status"
                variant="status"
                :tone="activeAccess.last_probe_status === 'succeeded' ? 'success' : 'error'"
              >
                {{ t(`project.environment.probeStates.${activeAccess.last_probe_status}`) }}
              </AppBadge>
              <span
                v-if="
                  activeAccess.last_probe_status &&
                  activeAccess.last_probe_revision !== activeAccess.revision
                "
                class="text-muted-foreground"
              >
                ({{ t('project.environment.access.probeStale') }})
              </span>
              <span v-else-if="!activeAccess.last_probe_status" class="text-muted-foreground">
                {{ t('common.notSet') }}
              </span>
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('project.environment.lastProbeAt') }}</dt>
            <dd class="text-muted-foreground">
              {{
                activeAccess.last_probe_at
                  ? formatTime(activeAccess.last_probe_at)
                  : t('common.notSet')
              }}
            </dd>
          </div>
          <div v-if="activeAccess.target_type === 'local'" class="flex gap-2">
            <dt>{{ t('project.environment.access.localNode') }}</dt>
            <dd class="min-w-0 break-all text-foreground">
              {{ activeAccess.local_node_id || t('common.notSet') }}
            </dd>
          </div>
          <div v-if="activeAccess.target_type === 'ssh' && activeAccess.ssh" class="flex gap-2">
            <dt>{{ t('project.environment.hostIdentityPolicy') }}</dt>
            <dd class="text-foreground">
              {{
                t(
                  `project.environment.hostIdentityPolicies.${activeAccess.ssh.host_identity_policy}`
                )
              }}
            </dd>
          </div>
          <div
            v-if="activeAccess.target_type === 'ssh' && activeAccess.ssh"
            class="flex gap-2 sm:col-span-2"
          >
            <dt>{{ t('project.environment.hostKeyFingerprint') }}</dt>
            <dd class="min-w-0 break-all text-foreground">
              {{ activeAccess.ssh.host_key_fingerprint || t('common.notSet') }}
            </dd>
          </div>
          <div class="flex gap-2 sm:col-span-2">
            <dt>{{ t('project.environment.lastProbeDiagnostic') }}</dt>
            <dd class="min-w-0 break-words text-muted-foreground">
              {{ activeAccess.last_probe_diagnostic || t('common.notSet') }}
            </dd>
          </div>
        </dl>
      </DetailInfoCard>
    </template>

    <EnvironmentBaseDialog
      v-model:open="isBaseDialogOpen"
      :environment="environment"
      :busy="operating"
      :submit-error="baseSubmitError"
      @submit="saveEnvironmentBase"
    />

    <EnvironmentAccessDialog
      v-model:open="isAccessDialogOpen"
      :environment="environment"
      :access="editingAccess"
      :busy="operating"
      :submit-error="accessSubmitError"
      @create="createAccess"
      @update="updateAccess"
    />

    <AppDialog
      v-model:open="isDeleteDialogOpen"
      :title="t('project.environment.access.deleteTitle')"
      width-class="w-[min(420px,calc(100vw-32px))]"
    >
      <p class="text-sm text-foreground">
        {{
          t('project.environment.access.deleteConfirm', {
            name: deletingAccess?.name || '',
          })
        }}
      </p>
      <p v-if="deleteSubmitError" class="app-field-error mt-3" role="alert">
        {{ deleteSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          variant="destructive"
          :confirm-label="t('common.delete')"
          @cancel="isDeleteDialogOpen = false"
          @confirm="deleteAccess"
        />
      </template>
    </AppDialog>

    <SshInitializationCommandDialog
      v-model:open="showSshCommandDialog"
      :command="sshCommand"
      :loading="loadingSshCommand"
      :error="sshCommandError"
    />

    <EnvironmentTerminalDrawer
      v-if="environment && activeAccess && projectStore.activeProjectId"
      :key="terminalDrawerKey"
      v-model:open="showTerminal"
      :project-id="projectStore.activeProjectId"
      :target-type="activeAccess.target_type"
      :access-name="activeAccess.name"
      :host="activeTerminalHost"
      :username="activeTerminalUsername"
    />
  </div>
</template>

<script setup lang="ts">
  import { KeyRound, Plus, RefreshCw, SquareTerminal } from '@lucide/vue';
  import { computed, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { projectEnvironmentApi } from '@/api/project/environment';
  import EnvironmentAccessDialog from '@/components/environment/EnvironmentAccessDialog.vue';
  import EnvironmentAccessTable from '@/components/environment/EnvironmentAccessTable.vue';
  import EnvironmentBaseDialog from '@/components/environment/EnvironmentBaseDialog.vue';
  import {
    canProbeEnvironmentAccess,
    findActiveEnvironmentAccess,
  } from '@/components/environment/environmentForm';
  import SshInitializationCommandDialog from '@/components/project/SshInitializationCommandDialog.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import type {
    EnvironmentAccessCreateReq,
    EnvironmentAccessResp,
    EnvironmentAccessUpdateReq,
    EnvironmentResp,
    ProjectEnvironmentUpdateReq,
  } from '@/gen/proto/orbit/v1/environment/environment';
  import { useProjectStore } from '@/stores/project';
  import { buildLinuxSshInitializationCommand } from '@/utils/linuxSshCommand';
  import { ApiError } from '@/utils/request';
  import { buildSshKeyComment } from '@/utils/sshKeyComment';
  import { formatTime } from '@/utils/time';
  import { buildWindowsSshInitializationCommand } from '@/utils/windowsSshCommand';
  import EnvironmentTerminalDrawer from '@/views/environment/components/EnvironmentTerminalDrawer.vue';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const { loading, execute } = useStatusAsync();
  const { loading: operating, execute: executeOperation } = useStatusAsync();

  const environment = ref<EnvironmentResp>();
  const loadError = ref('');

  const isBaseDialogOpen = ref(false);
  const baseSubmitError = ref('');

  const isAccessDialogOpen = ref(false);
  const editingAccess = ref<EnvironmentAccessResp>();
  const accessSubmitError = ref('');

  const isDeleteDialogOpen = ref(false);
  const deletingAccess = ref<EnvironmentAccessResp>();
  const deleteSubmitError = ref('');

  const probingAccessId = ref('');

  const showSshCommandDialog = ref(false);
  const loadingSshCommand = ref(false);
  const sshCommand = ref('');
  const sshCommandError = ref('');

  const showTerminal = ref(false);

  const activeAccess = computed(() => findActiveEnvironmentAccess(environment.value));

  const canProbeActiveAccess = computed(() =>
    Boolean(
      activeAccess.value &&
      canProbeEnvironmentAccess(activeAccess.value, environment.value?.current_node_id || '')
    )
  );

  const activeTerminalHost = computed(() => {
    if (!activeAccess.value) {
      return '';
    }
    if (activeAccess.value.target_type === 'local') {
      return environment.value?.local_display?.host || '';
    }
    return activeAccess.value.ssh?.host || '';
  });

  const activeTerminalUsername = computed(() => {
    if (!activeAccess.value) {
      return '';
    }
    if (activeAccess.value.target_type === 'local') {
      return environment.value?.local_display?.username || '';
    }
    return activeAccess.value.ssh?.username || '';
  });

  const terminalDrawerKey = computed(() => {
    if (!environment.value || !activeAccess.value || !projectStore.activeProjectId) {
      return '';
    }
    return `${projectStore.activeProjectId}:${environment.value.id}:${activeAccess.value.id}:${environment.value.target_revision}:${activeAccess.value.revision}`;
  });

  async function fetchEnvironment() {
    showTerminal.value = false;
    const projectId = projectStore.activeProjectId;
    showSshCommandDialog.value = false;
    sshCommand.value = '';
    sshCommandError.value = '';
    if (!projectId) {
      environment.value = undefined;
      loadError.value = '';
      return;
    }
    loadError.value = '';
    try {
      await execute(async () => {
        const result = await projectEnvironmentApi.get(projectId);
        if (projectStore.activeProjectId === projectId) {
          environment.value = result;
        }
      });
    } catch (error: unknown) {
      if (projectStore.activeProjectId !== projectId) {
        return;
      }
      if (error instanceof ApiError && error.code === 'not_found') {
        await router.replace({
          name: 'ProjectInitialization',
          params: { id: projectId },
          query: { redirect: route.fullPath },
        });
        return;
      }
      loadError.value =
        error instanceof Error ? error.message : t('project.environment.loadFailed');
    }
  }

  function openEditBaseDialog() {
    baseSubmitError.value = '';
    isBaseDialogOpen.value = true;
  }

  async function saveEnvironmentBase(payload: ProjectEnvironmentUpdateReq) {
    baseSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    try {
      await executeOperation(async () => {
        environment.value = await projectEnvironmentApi.update(projectId, payload);
        showSshCommandDialog.value = false;
        sshCommand.value = '';
        sshCommandError.value = '';
        toast.success(t('project.environment.updated'));
        isBaseDialogOpen.value = false;
      });
    } catch (error: unknown) {
      baseSubmitError.value =
        error instanceof Error ? error.message : t('project.environment.saveFailed');
    }
  }

  function openCreateAccessDialog() {
    editingAccess.value = undefined;
    accessSubmitError.value = '';
    isAccessDialogOpen.value = true;
  }

  function openEditAccessDialog(access: EnvironmentAccessResp) {
    editingAccess.value = access;
    accessSubmitError.value = '';
    isAccessDialogOpen.value = true;
  }

  async function createAccess(payload: EnvironmentAccessCreateReq) {
    accessSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    try {
      await executeOperation(async () => {
        const updated = await projectEnvironmentApi.createAccess(projectId, payload);
        environment.value = updated;
        const created = updated.accesses.find((item) => item.name === payload.name);
        if (created?.target_may_be_shared) {
          toast.warning(t('project.environment.targetMayBeSharedWarning'), 8000);
        } else {
          toast.success(t('project.environment.access.created'));
        }
        isAccessDialogOpen.value = false;
      });
    } catch (error: unknown) {
      accessSubmitError.value =
        error instanceof Error ? error.message : t('project.environment.access.saveFailed');
    }
  }

  async function updateAccess(accessId: string, payload: EnvironmentAccessUpdateReq) {
    accessSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    try {
      await executeOperation(async () => {
        const updated = await projectEnvironmentApi.updateAccess(projectId, accessId, payload);
        environment.value = updated;
        const target = updated.accesses.find((item) => item.id === accessId);
        if (target?.target_may_be_shared) {
          toast.warning(t('project.environment.targetMayBeSharedWarning'), 8000);
        } else {
          toast.success(t('project.environment.access.updated'));
        }
        isAccessDialogOpen.value = false;
      });
    } catch (error: unknown) {
      accessSubmitError.value =
        error instanceof Error ? error.message : t('project.environment.access.saveFailed');
    }
  }

  function confirmDeleteAccess(access: EnvironmentAccessResp) {
    deletingAccess.value = access;
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  async function deleteAccess() {
    deleteSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    const target = deletingAccess.value;
    if (!projectId || !target) {
      return;
    }
    try {
      await executeOperation(async () => {
        environment.value = await projectEnvironmentApi.deleteAccess(projectId, target.id);
        toast.success(t('project.environment.access.deleted'));
        isDeleteDialogOpen.value = false;
      });
    } catch (error: unknown) {
      deleteSubmitError.value =
        error instanceof Error ? error.message : t('project.environment.access.deleteFailed');
    }
  }

  async function activateAccess(access: EnvironmentAccessResp) {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    try {
      await executeOperation(async () => {
        environment.value = await projectEnvironmentApi.activateAccess(projectId, access.id);
        toast.success(t('project.environment.access.activated'));
      });
    } catch (error: unknown) {
      toast.error(
        error instanceof Error ? error.message : t('project.environment.access.activateFailed')
      );
    }
  }

  async function probeAccess(access: EnvironmentAccessResp) {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    probingAccessId.value = access.id;
    try {
      await executeOperation(async () => {
        const result = await projectEnvironmentApi.probeAccess(projectId, access.id);
        environment.value = result;
        const probed = result.accesses.find((item) => item.id === access.id);
        if (probed?.last_probe_status === 'succeeded') {
          toast.success(t('project.environment.probeSucceeded'));
          return;
        }
        toast.error(probed?.last_probe_diagnostic || t('project.environment.probeFailed'));
      });
    } catch (error: unknown) {
      toast.error(error instanceof Error ? error.message : t('project.environment.probeFailed'));
    } finally {
      probingAccessId.value = '';
    }
  }

  async function openSshCommand(access: EnvironmentAccessResp) {
    const projectId = projectStore.activeProjectId;
    const projectName = projectStore.activeProjectName;
    if (!projectId || access.target_type !== 'ssh') {
      return;
    }
    showSshCommandDialog.value = true;
    loadingSshCommand.value = true;
    sshCommand.value = '';
    sshCommandError.value = '';
    try {
      const result = await projectEnvironmentApi.prepareSSHCommand(projectId, access.id);
      if (!result.environment || !result.public_key) {
        throw new Error(t('project.initialization.sshCommandFailed'));
      }
      environment.value = result.environment;
      const resolvedAccess =
        result.access ??
        result.environment.accesses.find((item) => item.id === access.id) ??
        access;
      if (resolvedAccess.target_may_be_shared) {
        toast.warning(t('project.environment.targetMayBeSharedWarning'), 8000);
      }
      if (!resolvedAccess.ssh) {
        throw new Error(t('project.initialization.sshCommandFailed'));
      }
      const keyComment = buildSshKeyComment({
        keyCreatedAt: result.key_created_at,
        site: window.location.origin,
        sourceHost: result.source_host,
        projectName,
        projectId,
        environmentId: result.environment.id,
      });
      if (!keyComment) {
        throw new Error(t('project.initialization.sshCommandMetadataMissing'));
      }
      sshCommand.value =
        result.environment.platform === 'windows'
          ? buildWindowsSshInitializationCommand({
              host: resolvedAccess.ssh.host,
              port: resolvedAccess.ssh.port,
              username: resolvedAccess.ssh.username,
              workspaceRoot: result.environment.workspace_root,
              publicKey: result.public_key,
              keyComment,
            })
          : buildLinuxSshInitializationCommand({
              username: resolvedAccess.ssh.username,
              workspaceRoot: result.environment.workspace_root,
              publicKey: result.public_key,
              keyComment,
            });
    } catch (error: unknown) {
      sshCommandError.value =
        error instanceof Error ? error.message : t('project.initialization.sshCommandFailed');
    } finally {
      loadingSshCommand.value = false;
    }
  }

  watch(
    () =>
      [
        environment.value?.target_revision,
        activeAccess.value?.id,
        activeAccess.value?.revision,
      ] as const,
    () => {
      showTerminal.value = false;
    }
  );

  watch(
    () => projectStore.activeProjectId,
    () => {
      void fetchEnvironment();
    },
    { immediate: true }
  );
</script>
