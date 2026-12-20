<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="credential?.name ?? t('credential.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="credential"
          type="button"
          class="app-button"
          :disabled="operating || exporting"
          @click="handleExport"
        >
          <Download class="size-4" aria-hidden="true" />
          {{ t('credential.export') }}
        </button>
        <button
          v-if="credential"
          type="button"
          class="app-button-danger"
          :disabled="operating || exporting"
          @click="openDeleteModal"
        >
          <Trash2 class="size-4" aria-hidden="true" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button" @click="goBack">
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <DetailInfoCard
      :title="t('credential.basicInfo')"
      :loading="detailLoading"
      :editable="Boolean(credential)"
      :disabled="operating || exporting"
      @edit="openEditModal"
    >
      <AppEmptyState
        v-if="!projectStore.activeProjectId"
        :message="t('credential.selectProjectFirst')"
        size="compact"
      />
      <div v-else-if="detailError" class="flex flex-col items-center gap-3 py-10 text-center">
        <p class="text-sm text-destructive" role="alert">{{ detailError }}</p>
        <button type="button" class="app-button" :disabled="detailLoading" @click="fetchCredential">
          {{ t('common.retry') }}
        </button>
      </div>
      <dl v-else-if="credential" class="app-detail-info-grid">
        <div>
          <dt>{{ t('credential.fields.id') }}</dt>
          <dd class="break-all">{{ credential.id }}</dd>
        </div>
        <div>
          <dt>{{ t('credential.fields.name') }}</dt>
          <dd class="break-words">{{ credential.name }}</dd>
        </div>
        <div>
          <dt>{{ t('credential.fields.type') }}</dt>
          <dd>{{ credentialTypeLabel(credential.type, t) }}</dd>
        </div>
        <div>
          <dt>{{ t('credential.fields.subtype') }}</dt>
          <dd>{{ credentialSubtypeLabel(credential.type, credential.subtype, t) }}</dd>
        </div>
        <div>
          <dt>{{ t('common.createdAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(credential.created_at) }}</dd>
        </div>
        <div>
          <dt>{{ t('common.updatedAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(credential.updated_at) }}</dd>
        </div>
        <div class="sm:col-span-2">
          <dt>{{ t('credential.fields.data') }}</dt>
          <dd class="flex-1">
            <SensitiveValue
              class="app-code-content"
              :value="credential.data"
              :label="t('credential.fields.data')"
              :show-label="t('credential.showSecret')"
              :hide-label="t('credential.hideSecret')"
            />
          </dd>
        </div>
      </dl>
    </DetailInfoCard>

    <CredentialFormDialog
      :open="isEditModalOpen"
      mode="edit"
      :credential="credential"
      :busy="operating"
      :submit-error="editSubmitError"
      @update:open="handleEditDialogOpenChange"
      @submit="handleEditSubmit"
    />

    <CredentialDeleteDialog
      :open="isDeleteModalOpen"
      :credential-name="credential?.name"
      :busy="operating"
      :submit-error="deleteSubmitError"
      @update:open="handleDeleteDialogOpenChange"
      @confirm="handleDelete"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Download, Trash2 } from '@lucide/vue';
  import { onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { credentialApi } from '@/api/credential/credential';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import SensitiveValue from '@/components/ui/SensitiveValue.vue';
  import { useToast } from '@/composables/useToast';
  import type { CredentialDetailResp } from '@/gen/proto/orbit/v1/credential/credential';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';
  import CredentialDeleteDialog from './components/CredentialDeleteDialog.vue';
  import CredentialFormDialog, {
    type CredentialFormSubmitPayload,
  } from './components/CredentialFormDialog.vue';
  import { isAbortError } from '@/utils/api-error';
  import { credentialSubtypeLabel, credentialTypeLabel } from './credentialForm';

  const props = defineProps<{ id: string }>();
  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const credential = ref<CredentialDetailResp>();
  const detailLoading = ref(false);
  const detailError = ref('');
  const operating = ref(false);
  const exporting = ref(false);
  const isEditModalOpen = ref(false);
  const isDeleteModalOpen = ref(false);
  const editSubmitError = ref('');
  const deleteSubmitError = ref('');

  let active = true;
  let detailSeq = 0;
  let opSeq = 0;
  let exportSeq = 0;
  let detailAbort: AbortController | undefined;
  let opAbort: AbortController | undefined;
  let exportAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    detailSeq += 1;
    opSeq += 1;
    exportSeq += 1;
    detailAbort?.abort();
    detailAbort = undefined;
    opAbort?.abort();
    opAbort = undefined;
    exportAbort?.abort();
    exportAbort = undefined;
  });

  function goBack() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/repository-credential') : '/projects');
  }

  async function fetchCredential() {
    const projectId = projectStore.activeProjectId;
    const credentialId = props.id;
    const seq = ++detailSeq;
    detailAbort?.abort();
    detailAbort = undefined;
    if (!projectId) {
      credential.value = undefined;
      detailError.value = '';
      detailLoading.value = false;
      return;
    }
    const controller = new AbortController();
    detailAbort = controller;
    detailLoading.value = true;
    detailError.value = '';
    try {
      const item = await credentialApi.get(projectId, credentialId, controller.signal);
      if (
        !active ||
        seq !== detailSeq ||
        projectStore.activeProjectId !== projectId ||
        props.id !== credentialId
      ) {
        return;
      }
      credential.value = item;
    } catch (error) {
      if (
        !active ||
        seq !== detailSeq ||
        projectStore.activeProjectId !== projectId ||
        props.id !== credentialId ||
        isAbortError(error)
      ) {
        return;
      }
      credential.value = undefined;
      detailError.value = error instanceof Error ? error.message : t('credential.loadDetailFailed');
    } finally {
      if (detailAbort === controller) {
        detailAbort = undefined;
      }
      if (active && seq === detailSeq) {
        detailLoading.value = false;
      }
    }
  }

  function openEditModal() {
    if (operating.value || exporting.value || !credential.value) {
      return;
    }
    editSubmitError.value = '';
    isEditModalOpen.value = true;
  }

  function handleEditDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isEditModalOpen.value = nextOpen;
    if (!nextOpen) {
      editSubmitError.value = '';
    }
  }

  async function handleEditSubmit(payload: CredentialFormSubmitPayload) {
    if (payload.mode !== 'edit' || operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const credentialId = props.id;
    if (!projectId) {
      editSubmitError.value = t('credential.selectProjectFirst');
      return;
    }
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    editSubmitError.value = '';
    try {
      const updated = await credentialApi.update(
        projectId,
        credentialId,
        payload.data,
        controller.signal
      );
      if (
        !active ||
        seq !== opSeq ||
        projectStore.activeProjectId !== projectId ||
        props.id !== credentialId
      ) {
        return;
      }
      if (credential.value) {
        credential.value = {
          ...credential.value,
          name: updated.name,
          updated_at: updated.updated_at,
          data: payload.data.data !== undefined ? payload.data.data : credential.value.data,
        };
      }
      isEditModalOpen.value = false;
      editSubmitError.value = '';
      toast.success(t('credential.updateSuccess'));
    } catch (error) {
      if (
        active &&
        seq === opSeq &&
        projectStore.activeProjectId === projectId &&
        props.id === credentialId &&
        !isAbortError(error)
      ) {
        editSubmitError.value = error instanceof Error ? error.message : t('credential.saveFailed');
      }
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
      if (active && seq === opSeq) {
        operating.value = false;
      }
    }
  }

  function openDeleteModal() {
    if (operating.value || exporting.value || !credential.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteModalOpen.value = true;
  }

  function handleDeleteDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isDeleteModalOpen.value = nextOpen;
    if (!nextOpen) {
      deleteSubmitError.value = '';
    }
  }

  async function handleDelete() {
    if (operating.value || exporting.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const credentialId = props.id;
    if (!projectId) {
      deleteSubmitError.value = t('credential.selectProjectFirst');
      return;
    }
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    deleteSubmitError.value = '';
    try {
      await credentialApi.delete(projectId, credentialId, controller.signal);
      if (
        !active ||
        seq !== opSeq ||
        projectStore.activeProjectId !== projectId ||
        props.id !== credentialId
      ) {
        return;
      }
      isDeleteModalOpen.value = false;
      deleteSubmitError.value = '';
      toast.success(t('credential.deleteSuccess'));
      await router.push(projectPath(projectId, '/repository-credential'));
    } catch (error) {
      if (
        active &&
        seq === opSeq &&
        projectStore.activeProjectId === projectId &&
        props.id === credentialId &&
        !isAbortError(error)
      ) {
        deleteSubmitError.value =
          error instanceof Error ? error.message : t('credential.deleteFailed');
      }
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
      if (active && seq === opSeq) {
        operating.value = false;
      }
    }
  }

  async function handleExport() {
    if (exporting.value || operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const credentialId = props.id;
    if (!projectId) {
      toast.error(t('credential.selectProjectFirst'));
      return;
    }
    const fileName = `${credential.value?.name || 'credential'}.json`;
    const seq = ++exportSeq;
    exportAbort?.abort();
    const controller = new AbortController();
    exportAbort = controller;
    exporting.value = true;
    try {
      const data = await credentialApi.exportCredential(projectId, credentialId, controller.signal);
      if (
        !active ||
        seq !== exportSeq ||
        projectStore.activeProjectId !== projectId ||
        props.id !== credentialId
      ) {
        return;
      }
      const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      try {
        const a = document.createElement('a');
        a.href = url;
        a.download = fileName;
        a.click();
      } finally {
        URL.revokeObjectURL(url);
      }
    } catch (error) {
      if (
        active &&
        seq === exportSeq &&
        projectStore.activeProjectId === projectId &&
        props.id === credentialId &&
        !isAbortError(error)
      ) {
        toast.error(error instanceof Error ? error.message : t('credential.exportFailed'));
      }
    } finally {
      if (exportAbort === controller) {
        exportAbort = undefined;
      }
      if (active && seq === exportSeq) {
        exporting.value = false;
      }
    }
  }

  watch(
    () => [projectStore.activeProjectId, props.id] as const,
    () => {
      opSeq += 1;
      exportSeq += 1;
      opAbort?.abort();
      opAbort = undefined;
      exportAbort?.abort();
      exportAbort = undefined;
      operating.value = false;
      exporting.value = false;
      credential.value = undefined;
      detailError.value = '';
      isEditModalOpen.value = false;
      isDeleteModalOpen.value = false;
      editSubmitError.value = '';
      deleteSubmitError.value = '';
      void fetchCredential();
    },
    { immediate: true }
  );
</script>
