<template>
  <div class="space-y-6">
    <ToolbarRoot class="app-toolbar-simple" aria-label="凭据工具栏">
      <SearchControl
        v-model="searchText"
        placeholder="搜索凭据名称"
        :loading="status === 'loading'"
        @search="handleSearch"
      />
      <SelectControl
        :model-value="typeFilter"
        :options="credentialTypeOptions"
        :disabled="status === 'loading'"
        aria-label="按凭据类型筛选"
        placeholder="全部类型"
        width-class="w-40"
        @update:model-value="changeTypeFilter($event as CredentialType | '')"
      />
      <div class="flex items-center gap-3">
        <button class="app-button px-5" @click="triggerImport">
          <Upload class="size-4" />
          导入
        </button>
        <button class="app-button-primary px-5" @click="openCreateModal">
          <Plus class="size-4" />
          创建
        </button>
      </div>
    </ToolbarRoot>

    <div class="app-list-surface">
      <AppLoadingState v-if="status === 'loading'" />
      <div v-else-if="status === 'error'" class="text-center py-16 text-destructive">
        <p class="text-sm">{{ error || '加载失败' }}</p>
      </div>
      <AppEmptyState v-else-if="credentials.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table min-w-[880px]">
          <thead>
            <tr>
              <th>名称</th>
              <th>类型</th>
              <th>子类</th>
              <th>创建时间</th>
              <th>更新时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="cred in credentials" :key="cred.id">
              <td>
                <router-link :to="`/repository-credential/${cred.id}`" class="app-link">
                  {{ cred.name }}
                </router-link>
              </td>
              <td>{{ credentialTypeLabel(cred.type) }}</td>
              <td>
                <span class="text-sm text-muted-foreground">
                  {{ credentialSubtypeLabel(cred.type, cred.subtype) }}
                </span>
              </td>
              <td class="text-foreground"><AppTableTime :time="cred.created_at" /></td>
              <td class="text-foreground"><AppTableTime :time="cred.updated_at" /></td>
              <td class="app-table-actions">
                <button class="app-link mr-3" @click="openEditModal(cred)">编辑</button>
                <button class="app-link-danger" @click="confirmDelete(cred.id)">删除</button>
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

    <input ref="fileInput" type="file" accept=".json" class="hidden" @change="handleFileImport" />
  </div>

  <AppDialog
    v-model:open="showCredentialDialog"
    :title="isEditing ? '编辑凭据' : '创建凭据'"
    width-class="w-[min(600px,calc(100vw-32px))]"
  >
    <div class="space-y-4">
      <div class="space-y-1.5">
        <label class="app-field-label block">
          名称
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          v-model="form.name"
          type="text"
          placeholder="输入凭据名称"
          :class="errors.name ? 'app-input-error' : ''"
          :aria-invalid="errors.name ? 'true' : undefined"
          @input="errors.name = ''"
        />
        <p v-if="errors.name" class="app-field-error">{{ errors.name }}</p>
      </div>
      <div class="space-y-1.5">
        <label for="credential-type" class="app-field-label block">
          类型
          <span v-if="!isEditing" class="text-destructive">*</span>
        </label>
        <AppInput
          v-if="isEditing"
          id="credential-type"
          :model-value="credentialTypeLabel(form.type)"
          disabled
        />
        <SelectControl
          v-else
          id="credential-type"
          :model-value="form.type"
          :options="credentialTypeOptions"
          :invalid="!!errors.type"
          :aria-invalid="!!errors.type"
          :aria-describedby="errors.type ? 'credential-type-error' : undefined"
          placeholder="选择凭据类型"
          @update:model-value="setFormType($event as CredentialType | '')"
        />
        <p v-if="errors.type" id="credential-type-error" class="app-field-error">
          {{ errors.type }}
        </p>
      </div>
      <div v-if="form.type === 'git'" class="space-y-1.5">
        <label for="credential-subtype" class="app-field-label block">
          子类
          <span v-if="!isEditing" class="text-destructive">*</span>
        </label>
        <AppInput
          v-if="isEditing"
          id="credential-subtype"
          :model-value="credentialSubtypeLabel(form.type, form.subtype)"
          disabled
        />
        <SelectControl
          v-else
          id="credential-subtype"
          v-model="form.subtype"
          :options="gitCredentialSubtypeOptions"
          :invalid="!!errors.subtype"
          :aria-invalid="!!errors.subtype"
          :aria-describedby="errors.subtype ? 'credential-subtype-error' : undefined"
          placeholder="选择凭据子类"
          @update:model-value="clearSubtypeErrors"
        />
        <p v-if="errors.subtype" id="credential-subtype-error" class="app-field-error">
          {{ errors.subtype }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block">
          凭据内容
          <span class="text-destructive">*</span>
        </label>
        <AppTextarea
          v-model="form.data"
          rows="8"
          :placeholder="credentialDataPlaceholder(form.type, form.subtype)"
          :class="errors.data ? 'app-input-error' : ''"
          :aria-invalid="errors.data ? 'true' : undefined"
          @input="errors.data = ''"
        />
        <p v-if="errors.data" class="app-field-error">{{ errors.data }}</p>
        <p v-if="form.type === 'registry'" class="app-field-hint">格式：用户名:密码或令牌</p>
      </div>
    </div>
    <p v-if="credentialSubmitError" class="app-field-error mt-3" role="alert">
      {{ credentialSubmitError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="operating"
        @cancel="showCredentialDialog = false"
        @confirm="handleModalOk"
      />
    </template>
  </AppDialog>

  <AppDialog
    v-model:open="showDeleteDialog"
    title="确认删除"
    width-class="w-[min(420px,calc(100vw-32px))]"
  >
    <p class="text-sm text-foreground">确定要删除这个凭据吗？此操作不可恢复。</p>
    <p v-if="deleteSubmitError" class="app-field-error mt-3" role="alert">
      {{ deleteSubmitError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="operating"
        variant="destructive"
        @cancel="showDeleteDialog = false"
        @confirm="handleDelete"
      />
    </template>
  </AppDialog>

  <AppDialog
    v-model:open="showImportDialog"
    title="导入凭据"
    width-class="w-[min(600px,calc(100vw-32px))]"
  >
    <div class="space-y-4">
      <div class="space-y-1.5">
        <label class="app-field-label block">
          名称
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          v-model="importForm.name"
          type="text"
          placeholder="输入凭据名称"
          :class="importErrors.name ? 'app-input-error' : ''"
          :aria-invalid="importErrors.name ? 'true' : undefined"
          @input="importErrors.name = ''"
        />
        <p v-if="importErrors.name" class="app-field-error">{{ importErrors.name }}</p>
      </div>
      <div class="space-y-1.5">
        <label for="import-credential-type" class="app-field-label block">
          类型
          <span class="text-destructive">*</span>
        </label>
        <SelectControl
          id="import-credential-type"
          :model-value="importForm.type"
          :options="credentialTypeOptions"
          :invalid="!!importErrors.type"
          :aria-invalid="!!importErrors.type"
          :aria-describedby="importErrors.type ? 'import-credential-type-error' : undefined"
          placeholder="选择凭据类型"
          @update:model-value="setImportType($event as CredentialType | '')"
        />
        <p v-if="importErrors.type" id="import-credential-type-error" class="app-field-error">
          {{ importErrors.type }}
        </p>
      </div>
      <div v-if="importForm.type === 'git'" class="space-y-1.5">
        <label for="import-credential-subtype" class="app-field-label block">
          子类
          <span class="text-destructive">*</span>
        </label>
        <SelectControl
          id="import-credential-subtype"
          v-model="importForm.subtype"
          :options="gitCredentialSubtypeOptions"
          :invalid="!!importErrors.subtype"
          :aria-invalid="!!importErrors.subtype"
          :aria-describedby="importErrors.subtype ? 'import-credential-subtype-error' : undefined"
          placeholder="选择凭据子类"
          @update:model-value="clearImportSubtypeErrors"
        />
        <p v-if="importErrors.subtype" id="import-credential-subtype-error" class="app-field-error">
          {{ importErrors.subtype }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block">
          凭据内容
          <span class="text-destructive">*</span>
        </label>
        <AppTextarea
          v-model="importForm.data"
          rows="8"
          :placeholder="credentialDataPlaceholder(importForm.type, importForm.subtype)"
          :class="importErrors.data ? 'app-input-error' : ''"
          :aria-invalid="importErrors.data ? 'true' : undefined"
          @input="importErrors.data = ''"
        />
        <p v-if="importErrors.data" class="app-field-error">
          {{ importErrors.data }}
        </p>
        <p v-if="importForm.type === 'registry'" class="app-field-hint">格式：用户名:密码或令牌</p>
      </div>
    </div>
    <p v-if="importSubmitError" class="app-field-error mt-3" role="alert">
      {{ importSubmitError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="operating"
        @cancel="showImportDialog = false"
        @confirm="handleImportOk"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import { Plus, Upload } from '@lucide/vue';
  import { computed, nextTick, reactive, ref, watch } from 'vue';
  import { useRouter } from 'vue-router';
  import { credentialApi } from '@/api/credential/credential';
  import {
    credentialDataError,
    credentialDataPlaceholder,
    credentialSubtypeLabel,
    credentialTypeLabel,
    credentialTypeOptions,
    defaultCredentialSubtype,
    gitCredentialSubtypeOptions,
    normalizeCredentialSubtype,
    validateCredentialForm,
    type CredentialFormErrors,
    type CredentialType,
  } from './credentialForm';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import { useProjectStore } from '@/stores/project';
  import type {
    CredentialImportReq,
    CredentialResp,
  } from '@/gen/proto/orbit/v1/credential/credential';
  import { ToolbarRoot } from 'reka-ui';

  const toast = useToast();
  const router = useRouter();
  const projectStore = useProjectStore();
  const { status, error, execute } = useStatusAsync();
  const { loading: operating, execute: executeOp } = useStatusAsync();

  const credentials = ref<CredentialResp[]>([]);
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));
  const searchText = ref('');
  const typeFilter = ref<CredentialType | ''>('');

  const fileInput = ref<HTMLInputElement>();
  const showCredentialDialog = ref(false);
  const showDeleteDialog = ref(false);
  const showImportDialog = ref(false);
  const isEditing = ref(false);
  const currentId = ref('');
  const pendingDeleteId = ref('');

  const form = reactive({
    name: '',
    type: '',
    subtype: '',
    data: '',
  });
  const errors = reactive<CredentialFormErrors>({ name: '', type: '', subtype: '', data: '' });
  const credentialSubmitError = ref('');
  const deleteSubmitError = ref('');
  const importSubmitError = ref('');
  const importForm = reactive<CredentialImportReq>({
    version: '',
    name: '',
    type: '',
    subtype: '',
    data: '',
  });
  const importErrors = reactive<CredentialFormErrors>({
    name: '',
    type: '',
    subtype: '',
    data: '',
  });

  function validateModalForm() {
    if (isEditing.value) {
      errors.name = form.name.trim() ? '' : '请输入凭据名称';
      errors.type = '';
      errors.subtype = '';
      errors.data = credentialDataError(form.type, form.data);
      return !errors.name && !errors.data;
    }
    const result = validateCredentialForm(form);
    Object.assign(errors, result.errors);
    return result.valid;
  }

  async function fetchCredentials() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error('请先选择项目');
      return;
    }
    const selectedType = typeFilter.value;
    try {
      await execute(async () => {
        const res = await credentialApi.list(projectId, {
          page: pagination.current,
          per_page: pagination.pageSize,
          search: searchText.value.trim() || undefined,
          type: selectedType || undefined,
        });
        if (projectStore.activeProjectId !== projectId || typeFilter.value !== selectedType) {
          return;
        }
        credentials.value = res.items;
        pagination.total = res.total;
      });
    } catch {
      toast.error('获取凭据列表失败');
    }
  }

  function handleSearch() {
    pagination.current = 1;
    fetchCredentials();
  }

  function changeTypeFilter(type: CredentialType | '') {
    typeFilter.value = type;
    handleSearch();
  }

  function goPage(p: number) {
    pagination.current = p;
    fetchCredentials();
  }

  function handlePageSizeChange(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    fetchCredentials();
  }

  function openCreateModal() {
    isEditing.value = false;
    currentId.value = '';
    Object.assign(form, { name: '', data: '' });
    setFormType(typeFilter.value || 'git');
    errors.name = '';
    credentialSubmitError.value = '';
    showCredentialDialog.value = true;
  }

  async function openEditModal(record: CredentialResp) {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error('请先选择项目');
      return;
    }
    try {
      await executeOp(async () => {
        const detail = await credentialApi.get(projectId, record.id);
        if (projectStore.activeProjectId !== projectId) {
          return;
        }
        isEditing.value = true;
        currentId.value = record.id;
        Object.assign(form, {
          name: detail.name,
          type: detail.type,
          subtype: detail.subtype,
          data: detail.data,
        });
        Object.assign(errors, { name: '', type: '', subtype: '', data: '' });
        credentialSubmitError.value = '';
        showCredentialDialog.value = true;
      });
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '获取凭据详情失败');
    }
  }

  function setFormType(type: CredentialType | '') {
    form.type = type;
    form.subtype = defaultCredentialSubtype(type);
    errors.type = '';
    clearSubtypeErrors();
  }

  function clearSubtypeErrors() {
    errors.subtype = '';
    errors.data = '';
  }

  function setImportType(type: CredentialType | '') {
    importForm.type = type;
    importForm.subtype = defaultCredentialSubtype(type);
    importErrors.type = '';
    clearImportSubtypeErrors();
  }

  function clearImportSubtypeErrors() {
    importErrors.subtype = '';
    importErrors.data = '';
  }

  async function handleModalOk() {
    credentialSubmitError.value = '';
    if (!validateModalForm()) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      credentialSubmitError.value = '请先选择项目';
      return;
    }
    try {
      await executeOp(async () => {
        if (isEditing.value) {
          await credentialApi.update(projectId, currentId.value, {
            name: form.name,
            data: form.data,
          });
          toast.success('更新成功');
          showCredentialDialog.value = false;
          fetchCredentials();
        } else {
          const created = await credentialApi.create(projectId, {
            name: form.name,
            type: form.type,
            subtype: normalizeCredentialSubtype(form.type, form.subtype),
            data: form.data,
          });
          toast.success('创建成功');
          showCredentialDialog.value = false;
          await router.push(`/repository-credential/${created.id}`);
        }
      });
    } catch (error) {
      credentialSubmitError.value = error instanceof Error ? error.message : '操作失败';
    }
  }

  async function confirmDelete(id: string) {
    pendingDeleteId.value = id;
    deleteSubmitError.value = '';
    (document.activeElement as HTMLElement)?.blur();
    await nextTick();
    showDeleteDialog.value = true;
  }

  async function handleDelete() {
    deleteSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      deleteSubmitError.value = '请先选择项目';
      return;
    }
    try {
      await executeOp(async () => {
        await credentialApi.delete(projectId, pendingDeleteId.value);
        toast.success('删除成功');
        showDeleteDialog.value = false;
        fetchCredentials();
      });
    } catch (error) {
      deleteSubmitError.value = error instanceof Error ? error.message : '删除失败';
    }
  }

  function triggerImport() {
    fileInput.value?.click();
  }

  async function handleFileImport(event: Event) {
    const target = event.target as HTMLInputElement;
    const file = target.files?.[0];
    if (!file) {
      return;
    }
    try {
      const data = JSON.parse(await file.text()) as CredentialImportReq;
      if (!data.version) {
        toast.error('凭据导入文件缺少版本号');
        return;
      }
      Object.assign(importForm, {
        version: data.version,
        name: data.name || '',
        type: data.type || '',
        subtype: data.subtype || '',
        data: data.data || '',
      });
      Object.assign(importErrors, { name: '', type: '', subtype: '', data: '' });
      importSubmitError.value = '';
      showImportDialog.value = true;
    } catch {
      toast.error('解析文件失败');
    } finally {
      target.value = '';
    }
  }

  async function handleImportOk() {
    importSubmitError.value = '';
    const result = validateCredentialForm(importForm);
    Object.assign(importErrors, result.errors);
    if (!result.valid) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      importSubmitError.value = '请先选择项目';
      return;
    }
    try {
      await executeOp(async () => {
        await credentialApi.importCredential(projectId, {
          version: importForm.version,
          name: importForm.name,
          type: importForm.type,
          subtype: normalizeCredentialSubtype(importForm.type, importForm.subtype),
          data: importForm.data,
        });
        toast.success('导入成功');
        showImportDialog.value = false;
        fetchCredentials();
      });
    } catch (err) {
      importSubmitError.value = err instanceof Error ? err.message : '导入失败';
    }
  }

  watch(
    () => projectStore.activeProjectId,
    () => {
      showCredentialDialog.value = false;
      showDeleteDialog.value = false;
      showImportDialog.value = false;
      currentId.value = '';
      pendingDeleteId.value = '';
      form.data = '';
      importForm.data = '';
      credentials.value = [];
      searchText.value = '';
      typeFilter.value = '';
      pagination.current = 1;
      pagination.total = 0;
      void fetchCredentials();
    },
    { immediate: true }
  );
</script>
