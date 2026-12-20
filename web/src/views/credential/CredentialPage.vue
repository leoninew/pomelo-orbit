<template>
  <div class="space-y-6">
    <div class="app-toolbar-simple" role="toolbar" :aria-label="t('credential.toolbar')">
      <SearchControl
        v-model="searchText"
        :placeholder="t('credential.searchPlaceholder')"
        :disabled="!projectId || operating"
        :loading="listLoading"
        @search="handleSearch"
      />
      <SelectControl
        :model-value="typeFilter"
        :options="typeOptions"
        :disabled="!projectId || listLoading || operating"
        :aria-label="t('credential.typeFilterAriaLabel')"
        :placeholder="t('credential.allTypes')"
        width-class="w-40"
        @update:model-value="changeTypeFilter($event as CredentialType | '')"
      />
      <div class="flex items-center gap-3">
        <button
          type="button"
          class="app-button"
          :disabled="!projectId || operating"
          @click="triggerImport"
        >
          <Upload class="size-4" aria-hidden="true" />
          {{ t('common.import') }}
        </button>
        <button
          type="button"
          class="app-button-primary"
          :disabled="!projectId || operating"
          @click="openCreateModal"
        >
          <Plus class="size-4" aria-hidden="true" />
          {{ t('common.create') }}
        </button>
      </div>
    </div>

    <div class="app-list-surface">
      <AppEmptyState v-if="!projectId" :message="t('credential.selectProjectFirst')" />
      <AppLoadingState v-else-if="listLoading" />
      <div v-else-if="listError" class="flex flex-col items-center gap-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">{{ listError }}</p>
        <button type="button" class="app-button" :disabled="listLoading" @click="fetchCredentials">
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState v-else-if="credentials.length === 0" :message="t('credential.empty')" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[880px]">
          <colgroup>
            <col class="w-[24%]" />
            <col class="w-[14%]" />
            <col class="w-[18%]" />
            <col class="w-[16%]" />
            <col class="w-[16%]" />
            <col class="w-[12%]" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('credential.fields.name') }}</th>
              <th>{{ t('credential.fields.type') }}</th>
              <th>{{ t('credential.fields.subtype') }}</th>
              <th>{{ t('common.createdAt') }}</th>
              <th>{{ t('common.updatedAt') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="cred in credentials" :key="cred.id">
              <td class="overflow-hidden">
                <AppTruncatedText :text="cred.name" as-child>
                  <router-link
                    :to="
                      projectId
                        ? projectPath(projectId, `/repository-credential/${cred.id}`)
                        : '/projects'
                    "
                    class="app-link"
                  >
                    {{ cred.name }}
                  </router-link>
                </AppTruncatedText>
              </td>
              <td>{{ credentialTypeLabel(cred.type, t) }}</td>
              <td>
                <span class="text-sm text-muted-foreground">
                  {{ credentialSubtypeLabel(cred.type, cred.subtype, t) }}
                </span>
              </td>
              <td class="text-foreground"><AppTableTime :time="cred.created_at" /></td>
              <td class="text-foreground"><AppTableTime :time="cred.updated_at" /></td>
              <td class="app-table-actions whitespace-nowrap">
                <button
                  type="button"
                  class="app-link mr-3"
                  :disabled="operating"
                  @click="openEditModal(cred)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  type="button"
                  class="app-link-danger"
                  :disabled="operating"
                  @click="openDeleteDialog(cred)"
                >
                  {{ t('common.delete') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        v-if="!listLoading && !listError && Boolean(projectId) && credentials.length > 0"
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="handlePageSizeChange"
      />
    </div>

    <input ref="fileInput" type="file" accept=".json" class="hidden" @change="handleFileImport" />
  </div>

  <CredentialFormDialog
    :open="showCredentialDialog"
    :mode="dialogMode"
    :initial-type="typeFilter"
    :credential="editingCredential"
    :busy="operating"
    :submit-error="credentialSubmitError"
    @update:open="handleFormDialogOpenChange"
    @submit="handleFormSubmit"
  />

  <CredentialImportDialog
    :open="showImportDialog"
    :initial-data="pendingImportData"
    :busy="operating"
    :submit-error="importSubmitError"
    @update:open="handleImportDialogOpenChange"
    @submit="handleImportSubmit"
  />

  <CredentialDeleteDialog
    :open="Boolean(pendingDelete)"
    :credential-name="pendingDelete?.name"
    :busy="operating"
    :submit-error="deleteSubmitError"
    @update:open="handleDeleteDialogOpenChange"
    @confirm="handleDelete"
  />
</template>

<script setup lang="ts">
  import { Plus, Upload } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { credentialApi } from '@/api/credential/credential';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type {
    CredentialImportReq,
    CredentialResp,
  } from '@/gen/proto/orbit/v1/credential/credential';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import CredentialDeleteDialog from './components/CredentialDeleteDialog.vue';
  import CredentialFormDialog, {
    type CredentialFormSubmitPayload,
  } from './components/CredentialFormDialog.vue';
  import { isAbortError } from '@/utils/api-error';
  import CredentialImportDialog from './components/CredentialImportDialog.vue';
  import {
    credentialSubtypeLabel,
    credentialTypeLabel,
    getCredentialTypeOptions,
    parseCredentialImportJson,
    type CredentialType,
  } from './credentialForm';

  const { t } = useI18n();
  const toast = useToast();
  const router = useRouter();
  const projectStore = useProjectStore();
  const projectId = computed(() => projectStore.activeProjectId);
  const typeOptions = computed(() => getCredentialTypeOptions(t));

  const credentials = ref<CredentialResp[]>([]);
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.max(1, Math.ceil(pagination.total / pagination.pageSize)));
  const searchText = ref('');
  const appliedSearch = ref('');
  const typeFilter = ref<CredentialType | ''>('');
  const listLoading = ref(false);
  const listError = ref('');
  const operating = ref(false);

  const fileInput = ref<HTMLInputElement>();
  const showCredentialDialog = ref(false);
  const dialogMode = ref<'create' | 'edit'>('create');
  const editingCredential = ref<CredentialResp>();
  const credentialSubmitError = ref('');

  const showImportDialog = ref(false);
  const pendingImportData = ref<CredentialImportReq>();
  const importSubmitError = ref('');

  const pendingDelete = ref<CredentialResp>();
  const deleteSubmitError = ref('');

  let active = true;
  let listSeq = 0;
  let opSeq = 0;
  let listAbort: AbortController | undefined;
  let opAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    listSeq += 1;
    opSeq += 1;
    listAbort?.abort();
    listAbort = undefined;
    opAbort?.abort();
    opAbort = undefined;
    pendingImportData.value = undefined;
  });

  async function fetchCredentials() {
    const currentProject = projectId.value;
    const selectedType = typeFilter.value;
    const seq = ++listSeq;
    listAbort?.abort();
    listAbort = undefined;
    if (!currentProject) {
      credentials.value = [];
      pagination.total = 0;
      listLoading.value = false;
      listError.value = '';
      return;
    }
    const controller = new AbortController();
    listAbort = controller;
    listLoading.value = true;
    listError.value = '';
    try {
      const res = await credentialApi.list(
        currentProject,
        {
          page: pagination.current,
          per_page: pagination.pageSize,
          search: appliedSearch.value || undefined,
          type: selectedType || undefined,
        },
        controller.signal
      );
      if (
        !active ||
        seq !== listSeq ||
        projectId.value !== currentProject ||
        typeFilter.value !== selectedType
      ) {
        return;
      }
      credentials.value = res.items;
      pagination.total = res.total;
    } catch (error) {
      if (!active || seq !== listSeq || projectId.value !== currentProject || isAbortError(error)) {
        return;
      }
      listError.value = error instanceof Error ? error.message : t('credential.loadFailed');
    } finally {
      if (listAbort === controller) {
        listAbort = undefined;
      }
      if (active && seq === listSeq) {
        listLoading.value = false;
      }
    }
  }

  function handleSearch() {
    appliedSearch.value = searchText.value.trim();
    pagination.current = 1;
    void fetchCredentials();
  }

  function changeTypeFilter(type: CredentialType | '') {
    if (type === typeFilter.value) {
      return;
    }
    typeFilter.value = type;
    pagination.current = 1;
    void fetchCredentials();
  }

  function goPage(p: number) {
    if (p < 1 || p > totalPages.value || p === pagination.current) {
      return;
    }
    pagination.current = p;
    void fetchCredentials();
  }

  function handlePageSizeChange(pageSize: number) {
    if (pageSize === pagination.pageSize) {
      return;
    }
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchCredentials();
  }

  function openCreateModal() {
    if (!projectId.value || operating.value) {
      return;
    }
    dialogMode.value = 'create';
    editingCredential.value = undefined;
    credentialSubmitError.value = '';
    showCredentialDialog.value = true;
  }

  function openEditModal(record: CredentialResp) {
    if (!projectId.value || operating.value) {
      return;
    }
    dialogMode.value = 'edit';
    editingCredential.value = record;
    credentialSubmitError.value = '';
    showCredentialDialog.value = true;
  }

  function handleFormDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    showCredentialDialog.value = nextOpen;
    if (!nextOpen) {
      editingCredential.value = undefined;
      credentialSubmitError.value = '';
    }
  }

  async function handleFormSubmit(payload: CredentialFormSubmitPayload) {
    if (operating.value) {
      return;
    }
    const currentProject = projectId.value;
    if (!currentProject) {
      credentialSubmitError.value = t('credential.selectProjectFirst');
      return;
    }
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    credentialSubmitError.value = '';
    try {
      if (payload.mode === 'edit') {
        const updated = await credentialApi.update(
          currentProject,
          payload.id,
          payload.data,
          controller.signal
        );
        if (!active || seq !== opSeq || projectId.value !== currentProject) {
          return;
        }
        showCredentialDialog.value = false;
        editingCredential.value = undefined;
        credentialSubmitError.value = '';
        toast.success(t('credential.updateSuccess'));
        if (!appliedSearch.value && credentials.value.some((item) => item.id === updated.id)) {
          credentials.value = credentials.value.map((item) =>
            item.id === updated.id ? updated : item
          );
        } else {
          void fetchCredentials();
        }
        return;
      }

      const created = await credentialApi.create(currentProject, payload.data, controller.signal);
      if (!active || seq !== opSeq || projectId.value !== currentProject) {
        return;
      }
      showCredentialDialog.value = false;
      credentialSubmitError.value = '';
      toast.success(t('credential.createSuccess'));
      await router.push(projectPath(currentProject, `/repository-credential/${created.id}`));
    } catch (error) {
      if (active && seq === opSeq && projectId.value === currentProject && !isAbortError(error)) {
        credentialSubmitError.value =
          error instanceof Error ? error.message : t('credential.saveFailed');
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

  function openDeleteDialog(record: CredentialResp) {
    if (operating.value) {
      return;
    }
    pendingDelete.value = record;
    deleteSubmitError.value = '';
  }

  function handleDeleteDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && !operating.value) {
      pendingDelete.value = undefined;
      deleteSubmitError.value = '';
    }
  }

  async function handleDelete() {
    const currentProject = projectId.value;
    const target = pendingDelete.value;
    if (!currentProject || !target || operating.value) {
      return;
    }
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    deleteSubmitError.value = '';
    try {
      await credentialApi.delete(currentProject, target.id, controller.signal);
      if (
        !active ||
        seq !== opSeq ||
        projectId.value !== currentProject ||
        pendingDelete.value?.id !== target.id
      ) {
        return;
      }
      pendingDelete.value = undefined;
      deleteSubmitError.value = '';
      toast.success(t('credential.deleteSuccess'));
      if (credentials.value.length === 1 && pagination.current > 1) {
        pagination.current -= 1;
      }
      void fetchCredentials();
    } catch (error) {
      if (
        active &&
        seq === opSeq &&
        projectId.value === currentProject &&
        pendingDelete.value?.id === target.id &&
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

  function triggerImport() {
    if (!projectId.value || operating.value) {
      return;
    }
    fileInput.value?.click();
  }

  async function handleFileImport(event: Event) {
    const target = event.target as HTMLInputElement;
    const file = target.files?.[0];
    if (!file || operating.value) {
      return;
    }
    const currentProject = projectId.value;
    try {
      const text = await file.text();
      if (!active || projectId.value !== currentProject) {
        return;
      }
      const parsed = parseCredentialImportJson(text);
      if (!parsed.ok) {
        if (parsed.reason === 'missing_version') {
          toast.error(t('credential.importMissingVersion'));
        } else if (parsed.reason === 'invalid_fields') {
          toast.error(t('credential.importInvalidFile'));
        } else {
          toast.error(t('credential.importParseFailed'));
        }
        return;
      }
      pendingImportData.value = parsed.value;
      importSubmitError.value = '';
      showImportDialog.value = true;
    } catch {
      if (active) {
        toast.error(t('credential.importParseFailed'));
      }
    } finally {
      target.value = '';
    }
  }

  function handleImportDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    showImportDialog.value = nextOpen;
    if (!nextOpen) {
      pendingImportData.value = undefined;
      importSubmitError.value = '';
    }
  }

  async function handleImportSubmit(payload: CredentialImportReq) {
    if (operating.value) {
      return;
    }
    const currentProject = projectId.value;
    if (!currentProject) {
      importSubmitError.value = t('credential.selectProjectFirst');
      return;
    }
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    importSubmitError.value = '';
    try {
      await credentialApi.importCredential(currentProject, payload, controller.signal);
      if (!active || seq !== opSeq || projectId.value !== currentProject) {
        return;
      }
      showImportDialog.value = false;
      pendingImportData.value = undefined;
      importSubmitError.value = '';
      toast.success(t('credential.importSuccess'));
      void fetchCredentials();
    } catch (error) {
      if (active && seq === opSeq && projectId.value === currentProject && !isAbortError(error)) {
        importSubmitError.value =
          error instanceof Error ? error.message : t('credential.importFailed');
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

  watch(
    projectId,
    () => {
      opSeq += 1;
      opAbort?.abort();
      opAbort = undefined;
      operating.value = false;
      showCredentialDialog.value = false;
      editingCredential.value = undefined;
      credentialSubmitError.value = '';
      showImportDialog.value = false;
      pendingImportData.value = undefined;
      importSubmitError.value = '';
      pendingDelete.value = undefined;
      deleteSubmitError.value = '';
      credentials.value = [];
      listError.value = '';
      searchText.value = '';
      appliedSearch.value = '';
      typeFilter.value = '';
      pagination.current = 1;
      pagination.total = 0;
      void fetchCredentials();
    },
    { immediate: true }
  );
</script>
