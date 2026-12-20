<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="repository?.name ?? t('repository.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="repository"
          type="button"
          class="app-button-primary"
          :disabled="operating"
          @click="openEditDialog"
        >
          <Pencil class="size-4" />
          {{ t('common.edit') }}
        </button>
        <router-link
          v-if="repository && projectStore.activeProjectId"
          :to="{
            path: projectPath(projectStore.activeProjectId, '/pipeline-run'),
            query: { repository_id: repository.id },
          }"
          class="app-button"
        >
          <History class="size-4" />
          {{ t('repository.runHistory') }}
        </router-link>
        <button
          v-if="repository"
          type="button"
          class="app-button-danger"
          :disabled="operating"
          @click="openDeleteDialog"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button" @click="goToRepositories">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loadStatus === 'loading'" size="section" />
    <section v-else-if="loadStatus === 'error'" class="app-surface space-y-4 p-6 text-center">
      <p class="text-sm text-destructive" role="alert">
        {{ loadError || t('repository.loadDetailFailed') }}
      </p>
      <button type="button" class="app-button" @click="fetchRepository">
        {{ t('common.retry') }}
      </button>
    </section>

    <template v-else-if="repository">
      <DetailInfoCard :title="t('repository.basicInfo')">
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('repository.name') }}</dt>
            <dd>{{ repository.name }}</dd>
          </div>
          <div>
            <dt>{{ t('repository.code') }}</dt>
            <dd>{{ repository.code }}</dd>
          </div>
          <div>
            <dt>{{ t('repository.repositoryType') }}</dt>
            <dd>
              {{
                repository.repository_type === 'local_directory'
                  ? t('repository.localDirectory')
                  : t('repository.remoteGit')
              }}
            </dd>
          </div>
          <div>
            <dt>{{ t('common.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(repository.created_at) }}</dd>
          </div>
          <div>
            <dt>{{ t('common.updatedAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(repository.updated_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard :title="t('repository.connectionConfig')">
        <dl class="app-detail-info-grid">
          <div class="sm:col-span-2">
            <dt>
              {{
                repository.repository_type === 'local_directory'
                  ? t('repository.localDirectory')
                  : t('repository.repositoryUrl')
              }}
            </dt>
            <dd class="break-all">
              {{ repository.repository_url }}
            </dd>
          </div>
          <div>
            <dt>{{ t('repository.defaultBranch') }}</dt>
            <dd>{{ repository.default_branch || DEFAULT_REPOSITORY_BRANCH }}</dd>
          </div>
          <div v-if="repository.repository_type !== 'local_directory'">
            <dt>{{ t('repository.gitCredential') }}</dt>
            <dd>
              <router-link
                v-if="repository.git_credential_id && projectStore.activeProjectId"
                :to="
                  projectPath(
                    projectStore.activeProjectId,
                    `/repository-credential/${repository.git_credential_id}`
                  )
                "
                class="app-link"
              >
                {{ repository.git_credential_name }}
              </router-link>
              <span v-else class="text-muted-foreground">
                {{ t('repository.credentialUnconfigured') }}
              </span>
            </dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard :title="t('repository.variablesConfig')">
        <template #actions>
          <button
            type="button"
            class="app-button-primary"
            :disabled="operating"
            @click="openAddVariableDialog"
          >
            <Plus class="size-4" />
            {{ t('repository.variables.add') }}
          </button>
        </template>
        <VariableDeclarationsTable
          :variables="repositoryVariables"
          :readonly="false"
          :disabled="operating"
          @edit="openEditVariableDialog"
          @delete="deleteVariable"
        />
      </DetailInfoCard>
    </template>

    <RepositoryFormDialog
      :open="isEditDialogOpen"
      :repository="repository"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      :field-errors="editFieldErrors"
      :submit-error="editFormError"
      @update:open="handleEditDialogOpenChange"
      @clear-submit-error="editFormError = ''"
      @submit="handleEditOk"
    />

    <RepositoryDeleteDialog
      :open="isDeleteDialogOpen"
      :repository-name="repository?.name"
      :busy="operating"
      :submit-error="deleteSubmitError"
      @update:open="handleDeleteDialogOpenChange"
      @confirm="handleDeleteOk"
    />

    <RepositoryVariableDialog
      :open="isAddVariableDialogOpen"
      mode="add"
      :existing-names="existingVariableNames"
      :busy="operating"
      :submit-error="addVariableSubmitError"
      @update:open="handleAddVariableDialogOpenChange"
      @submit="handleAddVariableOk"
    />

    <RepositoryVariableDialog
      :open="isEditVariableDialogOpen"
      mode="edit"
      :initial-variable="editingVariableDraft"
      :busy="operating"
      :submit-error="editVariableSubmitError"
      @update:open="handleEditVariableDialogOpenChange"
      @submit="handleEditVariableOk"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, History, Pencil, Plus, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { repositoryApi } from '@/api/repository/repository';
  import VariableDeclarationsTable from '@/components/pipeline/VariableDeclarationsTable.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import type { VariableDeclarationReq, VariableResp } from '@/gen/proto/orbit/v1/common/common';
  import type { RepositoryResp } from '@/gen/proto/orbit/v1/repository/repository';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';
  import {
    effectiveVariableValue,
    toVariableDeclarationRequest,
  } from '@/utils/variableDeclaration';
  import RepositoryDeleteDialog from './components/RepositoryDeleteDialog.vue';
  import RepositoryFormDialog, {
    type RepositoryFormSubmitPayload,
  } from './components/RepositoryFormDialog.vue';
  import RepositoryVariableDialog, {
    type RepositoryVariableDraft,
  } from './components/RepositoryVariableDialog.vue';
  import {
    DEFAULT_REPOSITORY_BRANCH,
    repositoryFormFeedback,
    type RepositoryFormErrors,
  } from './repositoryForm';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const { loading: operating, execute: executeOp } = useAbortableRequest();

  let active = true;
  let fetchRequestSeq = 0;

  onUnmounted(() => {
    active = false;
    fetchRequestSeq += 1;
  });

  const repositoryId = computed(() => {
    const raw = route.params.id;
    return String(Array.isArray(raw) ? (raw[0] ?? '') : (raw ?? ''));
  });

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const repository = ref<RepositoryResp>();

  const isEditDialogOpen = ref(false);
  const editFieldErrors = ref<RepositoryFormErrors>({});
  const editFormError = ref('');

  const isDeleteDialogOpen = ref(false);
  const deleteSubmitError = ref('');

  const isAddVariableDialogOpen = ref(false);
  const addVariableSubmitError = ref('');

  const isEditVariableDialogOpen = ref(false);
  const editVariableSubmitError = ref('');
  const editingVariableDraft = ref<RepositoryVariableDraft | null>(null);

  const repositoryVariables = computed(() => repository.value?.variables ?? []);
  const existingVariableNames = computed(() =>
    repositoryVariables.value.map((variable) => variable.name)
  );
  const repositoryCustomVariables = computed(() =>
    repositoryVariables.value
      .filter((variable) => variable.editable && variable.configuration)
      .map((variable) =>
        toVariableDeclarationRequest({
          name: variable.name,
          description: variable.configuration?.description || '',
          default: variable.configuration?.default,
          value: variable.configuration?.value,
          secret: variable.configuration?.secret || false,
          source: 'repository_custom',
          editable: true,
          stage_id: '',
        })
      )
  );

  function normalizeValue(value: unknown): string {
    return value == null ? '' : String(value);
  }

  function isCurrentContext(projectId: string, targetRepoId: string): boolean {
    return (
      active && projectStore.activeProjectId === projectId && repositoryId.value === targetRepoId
    );
  }

  function resetAllState() {
    repository.value = undefined;
    loadError.value = '';
    isEditDialogOpen.value = false;
    editFieldErrors.value = {};
    editFormError.value = '';
    isDeleteDialogOpen.value = false;
    deleteSubmitError.value = '';
    isAddVariableDialogOpen.value = false;
    addVariableSubmitError.value = '';
    isEditVariableDialogOpen.value = false;
    editVariableSubmitError.value = '';
    editingVariableDraft.value = null;
  }

  function variableOverridesWith(nextVariable?: VariableDeclarationReq) {
    const next = repositoryCustomVariables.value.filter(
      (variable) => variable.name !== nextVariable?.name
    );
    const requests = next.map(toVariableDeclarationRequest);
    return nextVariable ? [...requests, nextVariable] : requests;
  }

  async function fetchRepository() {
    const projectId = projectStore.activeProjectId;
    const targetRepoId = repositoryId.value;
    const seq = ++fetchRequestSeq;
    if (!projectId || !targetRepoId) {
      loadStatus.value = 'idle';
      loadError.value = '';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const result = await repositoryApi.get(projectId, targetRepoId);
      if (!isCurrentContext(projectId, targetRepoId) || seq !== fetchRequestSeq) {
        return;
      }
      repository.value = result;
      loadStatus.value = 'success';
    } catch (error: unknown) {
      if (!isCurrentContext(projectId, targetRepoId) || seq !== fetchRequestSeq) {
        return;
      }
      repository.value = undefined;
      loadError.value = error instanceof Error ? error.message : t('repository.loadDetailFailed');
      loadStatus.value = 'error';
    }
  }

  function openEditDialog() {
    if (operating.value || !repository.value) {
      return;
    }
    editFieldErrors.value = {};
    editFormError.value = '';
    isEditDialogOpen.value = true;
  }

  function handleEditDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isEditDialogOpen.value = open;
    if (!open) {
      editFieldErrors.value = {};
      editFormError.value = '';
    }
  }

  async function handleEditOk(payload: RepositoryFormSubmitPayload) {
    if (operating.value) {
      return;
    }
    editFieldErrors.value = {};
    editFormError.value = '';
    const projectId = projectStore.activeProjectId;
    const targetRepoId = repositoryId.value;
    if (!projectId) {
      editFormError.value = t('repository.selectProjectFirst');
      return;
    }
    try {
      await executeOp(async () => {
        const updated = await repositoryApi.update(projectId, targetRepoId, {
          name: payload.name,
          repository_type: payload.repository_type,
          repository_url: payload.repository_url,
          git_credential_id:
            payload.repository_type === 'remote_git' ? payload.git_credential_id : '',
          default_branch: payload.default_branch,
        });
        if (!isCurrentContext(projectId, targetRepoId)) {
          return;
        }
        repository.value = updated;
        toast.success(t('repository.updateSuccess'));
        isEditDialogOpen.value = false;
      });
    } catch (error: unknown) {
      if (!isCurrentContext(projectId, targetRepoId)) {
        return;
      }
      const feedback = repositoryFormFeedback(error, t);
      if (feedback?.kind === 'field') {
        editFieldErrors.value = { ...feedback.errors };
      } else if (feedback?.kind === 'form') {
        editFormError.value = feedback.message;
      } else {
        editFormError.value = error instanceof Error ? error.message : t('repository.updateFailed');
      }
    }
  }

  function openDeleteDialog() {
    if (operating.value || !repository.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  function handleDeleteDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isDeleteDialogOpen.value = open;
    if (!open) {
      deleteSubmitError.value = '';
    }
  }

  function goToRepositories() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/repository') : '/projects');
  }

  async function handleDeleteOk() {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const targetRepoId = repositoryId.value;
    if (!projectId) {
      deleteSubmitError.value = t('repository.selectProjectFirst');
      return;
    }
    deleteSubmitError.value = '';
    try {
      await executeOp(async () => {
        await repositoryApi.delete(projectId, targetRepoId);
        if (!isCurrentContext(projectId, targetRepoId)) {
          return;
        }
        toast.success(t('repository.deleteSuccess'));
        isDeleteDialogOpen.value = false;
        await router.push(projectPath(projectId, '/repository'));
      });
    } catch (error: unknown) {
      if (!isCurrentContext(projectId, targetRepoId)) {
        return;
      }
      deleteSubmitError.value =
        error instanceof Error ? error.message : t('repository.deleteFailed');
    }
  }

  function openAddVariableDialog() {
    if (operating.value) {
      return;
    }
    addVariableSubmitError.value = '';
    isAddVariableDialogOpen.value = true;
  }

  function handleAddVariableDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isAddVariableDialogOpen.value = open;
    if (!open) {
      addVariableSubmitError.value = '';
    }
  }

  function openEditVariableDialog(variable: VariableResp) {
    if (operating.value || !variable.editable || !variable.configuration) {
      return;
    }
    editingVariableDraft.value = {
      name: variable.name,
      value: normalizeValue(effectiveVariableValue(variable.configuration)),
      description: variable.configuration.description,
      secret: variable.configuration.secret,
    };
    editVariableSubmitError.value = '';
    isEditVariableDialogOpen.value = true;
  }

  function handleEditVariableDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isEditVariableDialogOpen.value = open;
    if (!open) {
      editVariableSubmitError.value = '';
      editingVariableDraft.value = null;
    }
  }

  async function handleAddVariableOk(payload: RepositoryVariableDraft) {
    if (operating.value) {
      return;
    }
    addVariableSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    const targetRepoId = repositoryId.value;
    if (!projectId) {
      addVariableSubmitError.value = t('repository.selectProjectFirst');
      return;
    }
    try {
      await executeOp(async () => {
        const nextVariable: VariableDeclarationReq = {
          name: payload.name,
          description: payload.description,
          default: undefined,
          value: payload.value,
          secret: payload.secret,
          source: 'repository_custom',
          editable: true,
          stage_id: '',
        };
        const updated = await repositoryApi.update(projectId, targetRepoId, {
          variable_overrides: { items: variableOverridesWith(nextVariable) },
        });
        if (!isCurrentContext(projectId, targetRepoId)) {
          return;
        }
        repository.value = updated;
        toast.success(t('repository.variables.addSuccess'));
        isAddVariableDialogOpen.value = false;
      });
    } catch (error: unknown) {
      if (!isCurrentContext(projectId, targetRepoId)) {
        return;
      }
      addVariableSubmitError.value =
        error instanceof Error ? error.message : t('repository.variables.addFailed');
    }
  }

  async function handleEditVariableOk(payload: RepositoryVariableDraft) {
    if (operating.value) {
      return;
    }
    editVariableSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    const targetRepoId = repositoryId.value;
    if (!projectId) {
      editVariableSubmitError.value = t('repository.selectProjectFirst');
      return;
    }
    const current = repositoryCustomVariables.value.find(
      (variable) => variable.name === payload.name
    );
    if (!current) {
      editVariableSubmitError.value = t('repository.variables.targetMissing');
      return;
    }
    try {
      await executeOp(async () => {
        const updated = await repositoryApi.update(projectId, targetRepoId, {
          variable_overrides: {
            items: variableOverridesWith(
              toVariableDeclarationRequest({
                ...current,
                value: payload.value,
                description: payload.description,
                secret: payload.secret,
              })
            ),
          },
        });
        if (!isCurrentContext(projectId, targetRepoId)) {
          return;
        }
        repository.value = updated;
        toast.success(t('repository.variables.updateSuccess'));
        isEditVariableDialogOpen.value = false;
        editingVariableDraft.value = null;
      });
    } catch (error: unknown) {
      if (!isCurrentContext(projectId, targetRepoId)) {
        return;
      }
      editVariableSubmitError.value =
        error instanceof Error ? error.message : t('repository.variables.updateFailed');
    }
  }

  async function deleteVariable(variable: VariableResp) {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const targetRepoId = repositoryId.value;
    if (!projectId) {
      toast.error(t('repository.selectProjectFirst'));
      return;
    }
    try {
      await executeOp(async () => {
        const updated = await repositoryApi.update(projectId, targetRepoId, {
          variable_overrides: {
            items: repositoryCustomVariables.value
              .filter((item) => item.name !== variable.name)
              .map(toVariableDeclarationRequest),
          },
        });
        if (!isCurrentContext(projectId, targetRepoId)) {
          return;
        }
        repository.value = updated;
        toast.success(t('repository.variables.resetSuccess'));
      });
    } catch (error: unknown) {
      if (!isCurrentContext(projectId, targetRepoId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('repository.variables.resetFailed'));
    }
  }

  watch(
    [repositoryId, () => projectStore.activeProjectId],
    () => {
      fetchRequestSeq += 1;
      resetAllState();
      void fetchRepository();
    },
    { immediate: true }
  );
</script>
