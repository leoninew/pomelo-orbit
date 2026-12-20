<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="project?.name ?? t('project.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="project?.is_active"
          type="button"
          class="app-button"
          :disabled="operating || loadStatus === 'error'"
          @click="openEnvironment"
        >
          <Server class="size-4" />
          {{ t('project.environment.title') }}
        </button>
        <button
          type="button"
          class="app-button"
          :disabled="operating || !project || loadStatus === 'error'"
          @click="exportHandover"
        >
          <Download class="size-4" />
          {{ t('project.exportHandover') }}
        </button>
        <button type="button" class="app-button" :disabled="operating" @click="openHandoverImport">
          <Upload class="size-4" />
          {{ t('project.importHandover') }}
        </button>
        <button
          v-if="project && project.is_active"
          type="button"
          class="app-button-danger"
          :disabled="operating || loadStatus === 'error'"
          @click="openDeprecateModal"
        >
          <CircleMinus class="size-4" />
          {{ t('project.deprecate') }}
        </button>
        <template v-else-if="project">
          <button
            type="button"
            class="app-button"
            :disabled="operating || loadStatus === 'error'"
            @click="handleRestore"
          >
            <RotateCcw class="size-4" />
            {{ t('project.restore') }}
          </button>
          <button
            type="button"
            class="app-button-danger"
            :disabled="operating || loadStatus === 'error'"
            @click="openDeleteModal"
          >
            <Trash2 class="size-4" />
            {{ t('common.delete') }}
          </button>
        </template>
        <button type="button" class="app-button" @click="router.push('/projects')">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <DetailInfoCard
      :title="t('userManagement.basicInfo')"
      :loading="loadStatus === 'loading'"
      :editable="Boolean(project) && loadStatus !== 'error'"
      :disabled="operating"
      @edit="openEditModal"
    >
      <div v-if="loadStatus === 'error'" class="space-y-3 py-8 text-center">
        <p class="text-sm text-destructive" role="alert">
          {{ loadError || t('project.loadProjectFailed') }}
        </p>
        <button type="button" class="app-button" @click="fetchProject">
          {{ t('common.retry') }}
        </button>
      </div>
      <dl v-else-if="project" class="app-detail-info-grid">
        <div>
          <dt>{{ t('project.name') }}</dt>
          <dd>{{ project.name }}</dd>
        </div>
        <div>
          <dt>{{ t('project.code') }}</dt>
          <dd>{{ project.code }}</dd>
        </div>
        <div>
          <dt>{{ t('common.status') }}</dt>
          <dd>
            <AppBadge v-if="project.is_active" variant="status" tone="success">
              {{ t('project.active') }}
            </AppBadge>
            <AppBadge v-else variant="status" tone="default">
              {{ t('project.deprecated') }}
            </AppBadge>
          </dd>
        </div>
        <div>
          <dt>{{ t('common.createdAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(project.created_at) }}</dd>
        </div>
        <div>
          <dt>{{ t('common.updatedAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(project.updated_at) }}</dd>
        </div>
      </dl>
    </DetailInfoCard>

    <ProjectMembersCard
      :project-id="id"
      :disabled="operating || loadStatus === 'error' || !project"
    />

    <ProjectFormDialog
      :open="isEditModalOpen"
      :project="project"
      :busy="operating"
      :submit-error="editSubmitError"
      @update:open="handleEditModalOpenChange"
      @submit="handleEditOk"
    />

    <ProjectLifecycleDialogs
      :deprecate-open="isDeprecateModalOpen"
      :delete-open="isDeleteModalOpen"
      :deprecate-project-name="project?.name"
      :delete-project-name="project?.name"
      :busy="operating"
      :deprecate-error="deprecateSubmitError"
      :delete-error="deleteSubmitError"
      @update:deprecate-open="handleDeprecateModalOpenChange"
      @update:delete-open="handleDeleteModalOpenChange"
      @confirm-deprecate="handleDeprecate"
      @confirm-delete="handleDelete"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, CircleMinus, Download, RotateCcw, Server, Trash2, Upload } from '@lucide/vue';
  import { onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { projectApi } from '@/api/project/project';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import type { ProjectResp } from '@/gen/proto/orbit/v1/project/project';
  import { useProjectStore } from '@/stores/project';
  import { useProjectInitializationStore } from '@/stores/projectInitialization';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';
  import ProjectFormDialog from './components/ProjectFormDialog.vue';
  import ProjectLifecycleDialogs from './components/ProjectLifecycleDialogs.vue';
  import ProjectMembersCard from './components/ProjectMembersCard.vue';

  const props = defineProps<{ id: string }>();
  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const initializationStore = useProjectInitializationStore();
  const { loading: operating, execute: executeOp } = useAbortableRequest();

  let active = true;
  let projectRequestSeq = 0;

  onUnmounted(() => {
    active = false;
    projectRequestSeq += 1;
  });

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const project = ref<ProjectResp>();
  const isEditModalOpen = ref(false);
  const isDeprecateModalOpen = ref(false);
  const isDeleteModalOpen = ref(false);
  const editSubmitError = ref('');
  const deprecateSubmitError = ref('');
  const deleteSubmitError = ref('');

  function isCurrent(projectId: string): boolean {
    return active && props.id === projectId;
  }

  function resetState() {
    project.value = undefined;
    loadError.value = '';
    isEditModalOpen.value = false;
    isDeprecateModalOpen.value = false;
    isDeleteModalOpen.value = false;
    editSubmitError.value = '';
    deprecateSubmitError.value = '';
    deleteSubmitError.value = '';
  }

  async function fetchProject() {
    const targetId = props.id;
    const seq = ++projectRequestSeq;
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const resp = await projectApi.get(targetId);
      if (!isCurrent(targetId) || seq !== projectRequestSeq) {
        return;
      }
      project.value = resp;
      loadStatus.value = 'success';
    } catch (error: unknown) {
      if (!isCurrent(targetId) || seq !== projectRequestSeq) {
        return;
      }
      project.value = undefined;
      loadError.value = error instanceof Error ? error.message : t('project.loadProjectFailed');
      loadStatus.value = 'error';
    }
  }

  function openEditModal() {
    if (operating.value || !project.value) {
      return;
    }
    editSubmitError.value = '';
    isEditModalOpen.value = true;
  }

  function handleEditModalOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isEditModalOpen.value = nextOpen;
    if (!nextOpen) {
      editSubmitError.value = '';
    }
  }

  function openEnvironment() {
    projectStore.setActiveProject(props.id);
    void router.push(projectPath(props.id, '/environment'));
  }

  function openHandoverImport() {
    void router.push({ name: 'Projects', query: { handover: 'import' } });
  }

  function openDeprecateModal() {
    if (operating.value || !project.value) {
      return;
    }
    deprecateSubmitError.value = '';
    isDeprecateModalOpen.value = true;
  }

  function handleDeprecateModalOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isDeprecateModalOpen.value = nextOpen;
    if (!nextOpen) {
      deprecateSubmitError.value = '';
    }
  }

  function openDeleteModal() {
    if (operating.value || !project.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteModalOpen.value = true;
  }

  function handleDeleteModalOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isDeleteModalOpen.value = nextOpen;
    if (!nextOpen) {
      deleteSubmitError.value = '';
    }
  }

  async function handleDeprecate() {
    if (operating.value) {
      return;
    }
    const targetId = props.id;
    deprecateSubmitError.value = '';
    try {
      await executeOp(async () => {
        await projectStore.deprecateProject(targetId);
        if (!isCurrent(targetId)) {
          return;
        }
        toast.success(t('project.deprecatedToast'));
        isDeprecateModalOpen.value = false;
        await fetchProject();
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId)) {
        return;
      }
      deprecateSubmitError.value = error instanceof Error ? error.message : t('project.saveFailed');
    }
  }

  async function handleRestore() {
    if (operating.value) {
      return;
    }
    const targetId = props.id;
    try {
      await executeOp(async () => {
        await projectStore.restoreProject(targetId);
        if (!isCurrent(targetId)) {
          return;
        }
        toast.success(t('project.restoredToast'));
        await fetchProject();
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('project.restoreFailed'));
    }
  }

  async function handleDelete() {
    if (operating.value) {
      return;
    }
    const targetId = props.id;
    deleteSubmitError.value = '';
    try {
      await executeOp(async () => {
        await projectStore.deleteProject(targetId);
        initializationStore.clear(targetId);
        if (!isCurrent(targetId)) {
          return;
        }
        toast.success(t('project.deletedToast'));
        isDeleteModalOpen.value = false;
        await router.push('/projects');
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId)) {
        return;
      }
      deleteSubmitError.value = error instanceof Error ? error.message : t('project.deleteFailed');
    }
  }

  async function exportHandover() {
    if (operating.value || !project.value) {
      return;
    }
    const projectId = project.value.id;
    const projectCode = project.value.code;
    try {
      await executeOp(async () => {
        const packageDocument = await projectApi.exportHandover(projectId);
        const url = URL.createObjectURL(packageDocument);
        try {
          const anchor = document.createElement('a');
          anchor.href = url;
          anchor.download = `${projectCode || 'project'}.orbit-project-handover.json`;
          anchor.click();
          if (isCurrent(projectId)) {
            toast.success(t('project.handoverExported'));
          }
        } finally {
          window.setTimeout(() => {
            URL.revokeObjectURL(url);
          }, 1000);
        }
      });
    } catch (error: unknown) {
      if (!isCurrent(projectId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('project.handoverExportFailed'));
    }
  }

  async function handleEditOk(payload: { name: string; code: string }) {
    if (operating.value) {
      return;
    }
    const targetId = props.id;
    editSubmitError.value = '';
    try {
      await executeOp(async () => {
        const updated = await projectStore.updateProject(targetId, {
          name: payload.name,
        });
        if (!isCurrent(targetId)) {
          return;
        }
        project.value = updated;
        toast.success(t('project.updated'));
        isEditModalOpen.value = false;
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId)) {
        return;
      }
      editSubmitError.value = error instanceof Error ? error.message : t('project.saveFailed');
    }
  }

  watch(
    () => props.id,
    (nextId) => {
      projectRequestSeq += 1;
      resetState();
      if (nextId) {
        void fetchProject();
      } else {
        loadStatus.value = 'idle';
      }
    },
    { immediate: true }
  );
</script>
