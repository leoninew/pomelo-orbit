<template>
  <AppDialog
    :open="open"
    :title="editingId ? '编辑制品仓库' : '创建制品仓库'"
    @update:open="handleOpenChange"
  >
    <form v-if="draft" class="space-y-4" novalidate @submit.prevent="saveRegistry">
      <div v-for="field in textFields" :key="field.key" class="space-y-1.5">
        <label :for="`registry-${field.key}`" class="app-field-label block">
          {{ field.label }}
          <span v-if="field.required" class="text-destructive">*</span>
        </label>
        <AppInput
          :id="`registry-${field.key}`"
          v-model="draft[field.key]"
          :placeholder="field.placeholder"
          :disabled="saving"
          :required="field.required"
          :class="formErrors[field.key] ? 'app-input-error' : ''"
          :aria-invalid="formErrors[field.key] ? 'true' : undefined"
          :aria-describedby="formErrors[field.key] ? `registry-${field.key}-error` : undefined"
          @update:model-value="delete formErrors[field.key]"
        />
        <p
          v-if="formErrors[field.key]"
          :id="`registry-${field.key}-error`"
          class="app-field-error"
          role="alert"
        >
          {{ formErrors[field.key] }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label for="registry-credential" class="app-field-label block">
          推送凭据
          <span class="text-destructive">*</span>
        </label>
        <SelectControl
          id="registry-credential"
          :model-value="draft.credential_id"
          :options="credentialOptions"
          :placeholder="credentialPlaceholder"
          :disabled="saving || credentialsLoading || !!credentialsError"
          :invalid="!!formErrors.credential_id"
          aria-required="true"
          :aria-invalid="formErrors.credential_id ? 'true' : undefined"
          :aria-describedby="formErrors.credential_id ? 'registry-credential-error' : undefined"
          @update:model-value="selectCredential"
        />
        <p
          v-if="formErrors.credential_id"
          id="registry-credential-error"
          class="app-field-error"
          role="alert"
        >
          {{ formErrors.credential_id }}
        </p>
        <p v-if="credentialsError" class="app-field-error" role="alert">{{ credentialsError }}</p>
        <p v-else-if="!credentialsLoading && credentialOptions.length === 0" class="app-field-hint">
          尚无容器仓库类型凭据。
          <router-link to="/repository-credential" class="app-link">管理凭据</router-link>
        </p>
      </div>
      <p v-if="saveError" class="app-field-error" role="alert">{{ saveError }}</p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="saving"
        :confirm-disabled="credentialsLoading || !!credentialsError"
        :confirm-label="editingId ? '保存' : '创建'"
        @cancel="handleOpenChange(false)"
        @confirm="saveRegistry"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import { credentialApi } from '@/api/credential/credential';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import SelectControl, { type SelectOption } from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type {
    ArtifactRegistryCreateReq,
    ArtifactRegistryResp,
  } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import {
    type ArtifactRegistryFormErrors,
    validateArtifactRegistryForm,
  } from './artifactRegistryForm';

  const props = defineProps<{
    open: boolean;
    projectId: string | null;
    registry?: ArtifactRegistryResp;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    saved: [registry: ArtifactRegistryResp, isEdit: boolean];
  }>();

  const toast = useToast();
  const textFields = [
    { key: 'name', label: '名称', placeholder: '例如：构建镜像仓库', required: true },
    {
      key: 'host',
      label: 'Registry 主机',
      placeholder: '例如：registry.example.com:5000',
      required: true,
    },
    { key: 'namespace', label: '默认命名空间', placeholder: '例如：team/backend', required: false },
  ] as const;

  const draft = ref<ArtifactRegistryCreateReq>();
  const editingId = ref('');
  const formErrors = ref<ArtifactRegistryFormErrors>({});
  const credentialOptions = ref<SelectOption[]>([]);
  const credentialsLoading = ref(false);
  const credentialsError = ref('');
  const credentialPlaceholder = computed(() =>
    credentialsLoading.value ? '正在加载凭据…' : '选择推送凭据'
  );
  const saving = ref(false);
  const saveError = ref('');

  async function initEditor() {
    const currentProject = props.projectId;
    if (!currentProject) {
      return;
    }
    editingId.value = props.registry?.id ?? '';
    draft.value = props.registry
      ? {
          name: props.registry.name,
          host: props.registry.host,
          namespace: props.registry.namespace,
          credential_id: props.registry.credential_id,
        }
      : { name: '', host: '', namespace: '', credential_id: '' };
    const currentDraft = draft.value;
    formErrors.value = {};
    saveError.value = '';
    credentialOptions.value = [];
    credentialsError.value = '';
    credentialsLoading.value = true;
    try {
      const options: SelectOption[] = [];
      let page = 1;
      while (props.open && draft.value === currentDraft) {
        const result = await credentialApi.list(currentProject, {
          page,
          per_page: 100,
          type: 'registry',
        });
        for (const credential of result.items) {
          options.push({ value: credential.id, label: credential.name });
        }
        if (page >= result.pages) {
          break;
        }
        page += 1;
      }
      if (draft.value === currentDraft) {
        credentialOptions.value = options;
      }
    } catch (error) {
      if (draft.value === currentDraft) {
        credentialsError.value = error instanceof Error ? error.message : '获取推送凭据失败';
      }
    } finally {
      if (draft.value === currentDraft) {
        credentialsLoading.value = false;
      }
    }
  }

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && saving.value) {
      return;
    }
    emit('update:open', nextOpen);
  }

  function selectCredential(value: string | number) {
    if (!draft.value) {
      return;
    }
    draft.value.credential_id = String(value);
    delete formErrors.value.credential_id;
  }

  async function saveRegistry() {
    const currentProject = props.projectId;
    const currentDraft = draft.value;
    if (
      !currentProject ||
      !currentDraft ||
      saving.value ||
      credentialsLoading.value ||
      credentialsError.value
    ) {
      return;
    }
    saveError.value = '';
    const result = validateArtifactRegistryForm(currentDraft);
    formErrors.value = result.ok ? {} : result.errors;
    if (!result.ok) {
      return;
    }
    const id = editingId.value;
    saving.value = true;
    try {
      const saved = id
        ? await artifactRegistryApi.update(currentProject, id, result.value)
        : await artifactRegistryApi.create(currentProject, result.value);
      if (draft.value !== currentDraft) {
        return;
      }
      toast.success(id ? '已保存制品仓库' : '已创建制品仓库');
      emit('update:open', false);
      emit('saved', saved, Boolean(id));
    } catch (error) {
      if (draft.value === currentDraft) {
        saveError.value = error instanceof Error ? error.message : '保存制品仓库失败';
      }
    } finally {
      saving.value = false;
    }
  }

  watch(
    () => [props.open, props.projectId] as const,
    ([open]) => {
      if (open) {
        void initEditor();
      } else {
        draft.value = undefined;
      }
    },
    { immediate: true }
  );
</script>
