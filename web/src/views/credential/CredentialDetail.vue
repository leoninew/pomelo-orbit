<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="credential?.name ?? '凭据详情'" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="credential"
          class="app-button h-9 px-3"
          :disabled="operating"
          @click="handleExport"
        >
          <Download class="size-4" />
          导出
        </button>
        <button
          v-if="credential"
          class="app-button-danger h-9 px-3"
          :disabled="operating"
          @click="openDeleteModal"
        >
          <Trash2 class="size-4" />
          删除
        </button>
        <button class="app-button h-9 px-4" @click="$router.push('/repository-credential')">
          <ArrowLeft class="size-4" />
          返回
        </button>
      </div>
    </div>

    <DetailInfoCard
      title="基本信息"
      :loading="loading"
      :editable="Boolean(credential)"
      :disabled="operating"
      @edit="openEditModal"
    >
      <dl v-if="credential" class="app-detail-info-grid">
        <div class="flex gap-2">
          <dt>名称</dt>
          <dd class="text-foreground">{{ credential.name }}</dd>
        </div>
        <div class="flex gap-2">
          <dt>类型</dt>
          <dd class="text-foreground">{{ credentialTypeLabel(credential.type) }}</dd>
        </div>
        <div class="flex gap-2">
          <dt>子类</dt>
          <dd class="text-foreground">
            {{ credentialSubtypeLabel(credential.type, credential.subtype) }}
          </dd>
        </div>
        <div class="flex gap-2">
          <dt>创建时间</dt>
          <dd class="text-muted-foreground">{{ formatTime(credential.created_at) }}</dd>
        </div>
        <div class="flex gap-2 sm:col-span-2">
          <dt>凭据内容</dt>
          <dd class="min-w-0 flex-1">
            <SensitiveValue :value="credential.data" label="凭据内容" />
          </dd>
        </div>
      </dl>
    </DetailInfoCard>

    <AppDialog
      v-model:open="isEditModalOpen"
      title="编辑凭据"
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
            :class="errors.name ? 'app-input-error' : ''"
            :aria-invalid="errors.name ? 'true' : undefined"
            @input="errors.name = ''"
          />
          <p v-if="errors.name" class="app-field-error">{{ errors.name }}</p>
        </div>
        <div class="space-y-1.5">
          <label for="edit-credential-type" class="app-field-label block">类型</label>
          <AppInput
            id="edit-credential-type"
            :model-value="credential ? credentialTypeLabel(credential.type) : ''"
            disabled
          />
        </div>
        <div v-if="credential?.type === 'git'" class="space-y-1.5">
          <label for="edit-credential-subtype" class="app-field-label block">子类</label>
          <AppInput
            id="edit-credential-subtype"
            :model-value="credentialSubtypeLabel(credential.type, credential.subtype)"
            disabled
          />
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block">
            凭据内容
            <span class="text-destructive">*</span>
          </label>
          <AppTextarea
            v-model="form.data"
            :class="errors.data ? 'app-input-error' : ''"
            rows="8"
            :placeholder="
              credential ? credentialDataPlaceholder(credential.type, credential.subtype) : ''
            "
            :aria-invalid="errors.data ? 'true' : undefined"
            @input="errors.data = ''"
          />
          <p v-if="errors.data" class="app-field-error">{{ errors.data }}</p>
          <p v-if="credential?.type === 'registry'" class="app-field-hint">
            格式：用户名:密码或令牌
          </p>
        </div>
      </div>
      <p v-if="editSubmitError" class="app-field-error mt-3" role="alert">
        {{ editSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          @cancel="isEditModalOpen = false"
          @confirm="handleEditOk"
        />
      </template>
    </AppDialog>

    <AppDialog
      v-model:open="isDeleteModalOpen"
      title="删除凭据"
      width-class="w-[min(420px,calc(100vw-32px))]"
    >
      <p class="text-sm text-foreground">确定删除此凭据？</p>
      <p v-if="deleteSubmitError" class="app-field-error mt-3" role="alert">
        {{ deleteSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          variant="destructive"
          @cancel="isDeleteModalOpen = false"
          @confirm="handleDelete"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import { ArrowLeft, Download, Trash2 } from '@lucide/vue';
  import { reactive, ref, watch } from 'vue';
  import { useRouter } from 'vue-router';
  import { credentialApi } from '@/api/credential/credential';
  import {
    credentialDataError,
    credentialDataPlaceholder,
    credentialSubtypeLabel,
    credentialTypeLabel,
  } from './credentialForm';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import SensitiveValue from '@/components/ui/SensitiveValue.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import type { CredentialDetailResp } from '@/gen/proto/orbit/v1/credential/credential';
  import { useProjectStore } from '@/stores/project';
  import { formatTime } from '@/utils/time';

  const props = defineProps<{ id: string }>();
  const $router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const { loading, execute } = useStatusAsync();
  const { loading: operating, execute: executeOp } = useStatusAsync();

  const credential = ref<CredentialDetailResp>();
  const isEditModalOpen = ref(false);
  const isDeleteModalOpen = ref(false);
  const form = reactive({ name: '', data: '' });
  const errors = reactive({ name: '', data: '' });
  const editSubmitError = ref('');
  const deleteSubmitError = ref('');

  async function fetchCredential() {
    const projectId = projectStore.activeProjectId;
    const credentialId = props.id;
    if (!projectId) {
      toast.error('请先选择项目');
      return;
    }
    try {
      await execute(async () => {
        const item = await credentialApi.get(projectId, credentialId);
        if (projectStore.activeProjectId === projectId && props.id === credentialId) {
          credential.value = item;
        }
      });
    } catch {
      if (projectStore.activeProjectId !== projectId || props.id !== credentialId) {
        return;
      }
      toast.error('获取凭据详情失败');
    }
  }

  function openEditModal() {
    Object.assign(form, {
      name: credential.value?.name ?? '',
      data: credential.value?.data ?? '',
    });
    Object.assign(errors, { name: '', data: '' });
    editSubmitError.value = '';
    isEditModalOpen.value = true;
  }

  async function handleEditOk() {
    editSubmitError.value = '';
    errors.name = form.name.trim() ? '' : '请输入凭据名称';
    if (!credential.value) {
      return;
    }
    errors.data = credentialDataError(credential.value.type, form.data);
    if (errors.name || errors.data) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      editSubmitError.value = '请先选择项目';
      return;
    }
    try {
      await executeOp(async () => {
        await credentialApi.update(projectId, props.id, {
          name: form.name,
          data: form.data,
        });
        toast.success('更新成功');
        isEditModalOpen.value = false;
        fetchCredential();
      });
    } catch (err) {
      editSubmitError.value = err instanceof Error ? err.message : '操作失败';
    }
  }

  function openDeleteModal() {
    deleteSubmitError.value = '';
    isDeleteModalOpen.value = true;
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
        await credentialApi.delete(projectId, props.id);
        toast.success('删除成功');
        $router.push('/repository-credential');
      });
    } catch (err) {
      deleteSubmitError.value = err instanceof Error ? err.message : '删除失败';
    }
  }

  async function handleExport() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error('请先选择项目');
      return;
    }
    try {
      const data = await credentialApi.exportCredential(projectId, props.id);
      const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `${credential.value?.name ?? 'credential'}.json`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '导出失败');
    }
  }

  watch(
    () => [projectStore.activeProjectId, props.id] as const,
    () => {
      credential.value = undefined;
      isEditModalOpen.value = false;
      isDeleteModalOpen.value = false;
      form.data = '';
      void fetchCredential();
    },
    { immediate: true }
  );
</script>
