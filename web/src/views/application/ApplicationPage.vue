<template>
  <div class="space-y-6">
    <AppToolbar class="app-toolbar-simple" :aria-label="t('application.toolbar')">
      <SearchControl
        v-model="searchText"
        :placeholder="t('application.searchPlaceholder')"
        :loading="loadStatus === 'loading'"
        class="shrink-0"
        @search="handleSearch"
      />
      <div class="flex items-center gap-3">
        <button
          class="app-button-primary"
          :disabled="loadStatus === 'loading' || operating"
          @click="openCreateDialog"
        >
          <Plus class="size-4" />
          {{ t('application.createApplication') }}
        </button>
      </div>
    </AppToolbar>

    <div v-if="loadStatus === 'loading'" class="app-list-surface">
      <AppLoadingState />
    </div>
    <div v-else-if="loadStatus === 'error'" class="app-list-surface">
      <div class="py-16 text-center text-destructive">
        <p class="text-sm">{{ loadError || t('application.toast.loadFailed') }}</p>
      </div>
    </div>

    <div v-else class="app-list-surface">
      <AppEmptyState v-if="applications.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[960px]">
          <colgroup>
            <col class="w-[24%]" />
            <col class="w-[20%]" />
            <col class="w-[12%]" />
            <col class="w-[14%]" />
            <col class="w-[14%]" />
            <col class="w-[16%]" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('common.name') }}</th>
              <th>{{ t('application.code') }}</th>
              <th>{{ t('application.kind') }}</th>
              <th>{{ t('common.createdAt') }}</th>
              <th>{{ t('common.updatedAt') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="app in applications" :key="app.id">
              <td class="min-w-0">
                <AppTruncatedText :text="app.name" as-child>
                  <router-link
                    :to="
                      projectStore.activeProjectId
                        ? projectPath(projectStore.activeProjectId, `/application/${app.id}`)
                        : '/projects'
                    "
                    class="app-link"
                  >
                    {{ app.name }}
                  </router-link>
                </AppTruncatedText>
              </td>
              <td class="text-foreground"><AppTruncatedText class="text-sm" :text="app.code" /></td>
              <td>
                <AppBadge variant="pill" :tone="applicationKindTone(app.kind)">
                  {{ app.kind }}
                </AppBadge>
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="app.created_at" />
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="app.updated_at" />
              </td>
              <td class="app-table-actions">
                <div class="flex items-center gap-3 whitespace-nowrap">
                  <button class="app-link" :disabled="operating" @click="openEditDialog(app)">
                    {{ t('common.edit') }}
                  </button>
                  <button
                    class="app-link-danger"
                    :disabled="operating"
                    @click="openDeleteDialog(app)"
                  >
                    {{ t('common.delete') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="handlePageSizeChange"
      />
    </div>

    <AppDialog
      v-model:open="isCreateDialogOpen"
      :title="t('application.createApplication')"
      :busy="operating"
    >
      <form novalidate @submit.prevent="handleCreateOk">
        <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
        <ApplicationFormFields
          :form="createForm"
          :errors="createErrors"
          @clear-error="clearCreateError"
          @update:form="Object.assign(createForm, $event)"
        />
        <p v-if="createSubmitError" class="app-field-error mt-3" role="alert">
          {{ createSubmitError }}
        </p>
      </form>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.create')"
          @cancel="isCreateDialogOpen = false"
          @confirm="handleCreateOk"
        />
      </template>
    </AppDialog>

    <ApplicationEditDialog
      v-model:open="isEditDialogOpen"
      :application="editingApplication"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="editBusy = $event"
      @saved="handleApplicationUpdated"
    />

    <AppDialog
      v-model:open="isDeleteDialogOpen"
      :title="t('application.detail.dialog.confirmDelete')"
      :busy="operating"
      width-class="w-[min(420px,calc(100vw-32px))]"
    >
      <p class="mb-4 text-sm text-muted-foreground">
        {{
          t('application.detail.dialog.deleteApplicationConfirm', {
            name: pendingDeleteApplication?.name || '-',
          })
        }}
      </p>
      <p v-if="deleteSubmitError" class="app-field-error mt-3" role="alert">
        {{ deleteSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="isDeleteDialogOpen = false"
          @confirm="handleDeleteOk"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import AppToolbar from '@/components/ui/AppToolbar.vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { applicationApi } from '@/api/application/application';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import type { AsyncStatus } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import type {
    ApplicationCreateReq,
    ApplicationResp,
  } from '@/gen/proto/orbit/v1/application/application';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { applicationKindTone } from '@/utils/status';
  import ApplicationEditDialog from '@/views/application/components/ApplicationEditDialog.vue';
  import ApplicationFormFields from '@/views/application/components/ApplicationFormFields.vue';

  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const loadStatus = ref<AsyncStatus>('idle');
  const loadError = ref('');
  let loadRequestSeq = 0;

  const localOperating = ref(false);
  const editBusy = ref(false);
  const operating = computed(() => localOperating.value || editBusy.value);

  const applications = ref<ApplicationResp[]>([]);
  const searchText = ref('');
  const isCreateDialogOpen = ref(false);
  const isEditDialogOpen = ref(false);
  const isDeleteDialogOpen = ref(false);
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));
  const createForm = reactive<ApplicationCreateReq>({
    name: '',
    code: '',
    kind: 'standard',
  });
  const createErrors = reactive({ name: '', code: '' });
  const createSubmitError = ref('');
  const editingApplication = ref<ApplicationResp>();
  const pendingDeleteApplication = ref<ApplicationResp>();
  const deleteSubmitError = ref('');

  async function fetchApplications() {
    const requestSeq = ++loadRequestSeq;
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      applications.value = [];
      pagination.total = 0;
      loadStatus.value = 'idle';
      loadError.value = '';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const res = await applicationApi.list(projectId, {
        page: pagination.current,
        per_page: pagination.pageSize,
        search: searchText.value.trim() || undefined,
      });
      if (requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      applications.value = res.items;
      pagination.total = res.total;
      loadStatus.value = 'loaded';
    } catch (error) {
      if (requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      applications.value = [];
      pagination.total = 0;
      loadError.value = error instanceof Error ? error.message : t('application.toast.loadFailed');
      loadStatus.value = 'error';
      toast.error(t('application.toast.loadFailed'));
    }
  }

  function handleSearch() {
    pagination.current = 1;
    void fetchApplications();
  }

  function goPage(page: number) {
    pagination.current = page;
    void fetchApplications();
  }

  function handlePageSizeChange(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchApplications();
  }

  function validateCreateForm(errors: { name: string; code: string }) {
    errors.name = createForm.name.trim() ? '' : t('application.validation.nameRequired');
    errors.code = /^[a-z][a-z0-9-]*$/.test(createForm.code)
      ? ''
      : t('application.validation.codeInvalid');
    return !errors.name && !errors.code;
  }

  function openCreateDialog() {
    Object.assign(createForm, {
      name: '',
      code: '',
      kind: 'standard',
    });
    Object.assign(createErrors, { name: '', code: '' });
    createSubmitError.value = '';
    isCreateDialogOpen.value = true;
  }

  function openEditDialog(application: ApplicationResp) {
    editingApplication.value = application;
    isEditDialogOpen.value = true;
  }

  function handleApplicationUpdated(updated: ApplicationResp) {
    applications.value = applications.value.map((item) =>
      item.id === updated.id ? updated : item
    );
  }

  function openDeleteDialog(application: ApplicationResp) {
    pendingDeleteApplication.value = application;
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  async function handleDeleteOk() {
    const application = pendingDeleteApplication.value;
    if (!application || operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      deleteSubmitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    deleteSubmitError.value = '';
    localOperating.value = true;
    try {
      await applicationApi.delete(projectId, application.id);
      toast.success(t('application.toast.deleteSuccess'));
      isDeleteDialogOpen.value = false;
      pendingDeleteApplication.value = undefined;
      if (applications.value.length === 1 && pagination.current > 1) {
        pagination.current -= 1;
      }
      await fetchApplications();
    } catch (error) {
      deleteSubmitError.value =
        error instanceof Error ? error.message : t('application.toast.deleteFailed');
    } finally {
      localOperating.value = false;
    }
  }

  function clearCreateError(field: 'name' | 'code') {
    createErrors[field] = '';
  }

  async function handleCreateOk() {
    if (operating.value) {
      return;
    }
    createSubmitError.value = '';
    if (!validateCreateForm(createErrors)) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      createSubmitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    localOperating.value = true;
    try {
      const created = await applicationApi.create(projectId, {
        name: createForm.name.trim(),
        code: createForm.code,
        kind: createForm.kind,
      });
      toast.success(t('application.toast.createSuccess'));
      isCreateDialogOpen.value = false;
      await router.push(projectPath(projectId, `/application/${created.id}`));
    } catch (error) {
      createSubmitError.value =
        error instanceof Error ? error.message : t('application.toast.createFailed');
    } finally {
      localOperating.value = false;
    }
  }

  watch(
    () => projectStore.activeProjectId,
    () => {
      isCreateDialogOpen.value = false;
      isEditDialogOpen.value = false;
      isDeleteDialogOpen.value = false;
      editingApplication.value = undefined;
      pendingDeleteApplication.value = undefined;
      searchText.value = '';
      pagination.current = 1;
      void fetchApplications();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    loadRequestSeq += 1;
  });
</script>
