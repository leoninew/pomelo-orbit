<template>
  <div class="space-y-6">
    <div class="app-toolbar-simple" role="toolbar" :aria-label="t('credential.toolbar')">
      <SearchControl
        v-model="list.searchText"
        :placeholder="t('credential.searchPlaceholder')"
        :disabled="!list.projectId || actions.operating"
        :loading="list.listLoading"
        @search="list.handleSearch"
      />
      <SelectControl
        :model-value="list.typeFilter"
        :options="list.typeOptions"
        :disabled="!list.projectId || list.listLoading || actions.operating"
        :aria-label="t('credential.typeFilterAriaLabel')"
        :placeholder="t('credential.allTypes')"
        width-class="w-40"
        @update:model-value="list.changeTypeFilter($event as CredentialType | '')"
      />
      <div class="flex items-center gap-3">
        <button
          type="button"
          class="app-button"
          :disabled="!list.projectId || actions.operating"
          @click="actions.triggerImport"
        >
          <Upload class="size-4" aria-hidden="true" />
          {{ t('common.import') }}
        </button>
        <button
          type="button"
          class="app-button-primary"
          :disabled="!list.projectId || actions.operating"
          @click="actions.openCreateModal"
        >
          <Plus class="size-4" aria-hidden="true" />
          {{ t('common.create') }}
        </button>
      </div>
    </div>

    <CredentialListTable
      :project-id="list.projectId"
      :credentials="list.credentials"
      :list-loading="list.listLoading"
      :list-error="list.listError"
      :operating="actions.operating"
      :pagination="list.pagination"
      :total-pages="list.totalPages"
      @retry="list.fetchCredentials"
      @edit="actions.openEditModal"
      @delete="actions.openDeleteDialog"
      @change-page="list.goPage"
      @change-page-size="list.handlePageSizeChange"
    />

    <input
      ref="fileInput"
      type="file"
      accept=".json"
      class="hidden"
      @change="actions.handleFileImport"
    />
  </div>

  <CredentialFormDialog
    :open="actions.showCredentialDialog"
    :mode="actions.dialogMode"
    :initial-type="list.typeFilter"
    :credential="actions.editingCredential"
    :busy="actions.operating"
    :submit-error="actions.credentialSubmitError"
    @update:open="actions.handleFormDialogOpenChange"
    @submit="actions.handleFormSubmit"
  />

  <CredentialImportDialog
    :open="actions.showImportDialog"
    :initial-data="actions.pendingImportData"
    :busy="actions.operating"
    :submit-error="actions.importSubmitError"
    @update:open="actions.handleImportDialogOpenChange"
    @submit="actions.handleImportSubmit"
  />

  <CredentialDeleteDialog
    :open="Boolean(actions.pendingDelete)"
    :credential-name="actions.pendingDelete?.name"
    :busy="actions.operating"
    :submit-error="actions.deleteSubmitError"
    @update:open="actions.handleDeleteDialogOpenChange"
    @confirm="actions.handleDelete"
  />
</template>

<script setup lang="ts">
  import { Plus, Upload } from '@lucide/vue';
  import { onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import CredentialDeleteDialog from './components/CredentialDeleteDialog.vue';
  import CredentialFormDialog from './components/CredentialFormDialog.vue';
  import CredentialImportDialog from './components/CredentialImportDialog.vue';
  import CredentialListTable from './components/CredentialListTable.vue';
  import type { CredentialType } from './credentialForm';
  import { useCredentialList } from './useCredentialList';
  import { useCredentialPageActions } from './useCredentialPageActions';

  const { t } = useI18n();
  const fileInput = ref<HTMLInputElement>();

  let active = true;
  const listState = useCredentialList({ isActive: () => active });
  const actionsState = useCredentialPageActions({
    projectId: listState.projectId,
    credentials: listState.credentials,
    appliedSearch: listState.appliedSearch,
    pagination: listState.pagination,
    fileInput,
    isActive: () => active,
    fetchCredentials: listState.fetchCredentials,
  });

  watch(
    listState.projectId,
    () => {
      actionsState.resetActions();
      listState.resetListState();
      void listState.fetchCredentials();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    listState.cancelListRequests();
    actionsState.cancelPendingActions();
  });

  const list = reactive(listState);
  const actions = reactive(actionsState);
</script>
