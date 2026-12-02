<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="registry?.name ?? '制品仓库详情'" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="registry"
          type="button"
          class="app-button-danger h-9 px-3"
          :disabled="operating"
          @click="openDeleteModal"
        >
          <Trash2 class="size-4" />
          删除
        </button>
        <button
          type="button"
          class="app-button h-9 px-4"
          @click="router.push('/artifact-registry')"
        >
          <ArrowLeft class="size-4" />
          返回
        </button>
      </div>
    </div>

    <DetailInfoCard
      title="基本信息"
      :loading="loading"
      :editable="Boolean(registry)"
      :disabled="operating"
      @edit="openEditModal"
    >
      <dl v-if="registry" class="app-detail-info-grid">
        <div class="flex gap-2">
          <dt>ID</dt>
          <dd class="min-w-0 break-all text-foreground">{{ registry.id }}</dd>
        </div>
        <div class="flex gap-2">
          <dt>名称</dt>
          <dd class="min-w-0 break-words text-foreground">{{ registry.name }}</dd>
        </div>
        <div class="flex gap-2">
          <dt>Registry 主机</dt>
          <dd class="min-w-0 break-all text-foreground">{{ registry.host }}</dd>
        </div>
        <div class="flex gap-2">
          <dt>默认命名空间</dt>
          <dd class="min-w-0 break-all text-foreground">{{ registry.namespace || '无' }}</dd>
        </div>
        <div class="flex gap-2">
          <dt>推送凭据</dt>
          <dd class="min-w-0 break-words">
            <router-link
              v-if="registry.credential_id"
              :to="`/repository-credential/${registry.credential_id}`"
              class="app-link"
            >
              {{ registry.credential_name || registry.credential_id }}
            </router-link>
            <span v-else class="text-muted-foreground">未配置</span>
          </dd>
        </div>
      </dl>
    </DetailInfoCard>

    <ArtifactRegistryEditorDialog
      v-model:open="isEditModalOpen"
      :project-id="projectStore.activeProjectId"
      :registry="registry"
      @saved="handleEdited"
    />

    <AppDialog
      v-model:open="isDeleteModalOpen"
      title="删除制品仓库"
      width-class="w-[min(420px,calc(100vw-32px))]"
    >
      <p v-if="registry" class="break-words text-sm text-foreground">
        确定删除「{{ registry.name }}」？外部镜像和凭据不会被删除。
      </p>
      <p v-if="deleteSubmitError" class="app-field-error mt-3" role="alert">
        {{ deleteSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          variant="destructive"
          confirm-label="删除"
          @cancel="isDeleteModalOpen = false"
          @confirm="handleDelete"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Trash2 } from '@lucide/vue';
  import { ref, watch } from 'vue';
  import { useRouter } from 'vue-router';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import { useProjectStore } from '@/stores/project';
  import ArtifactRegistryEditorDialog from './ArtifactRegistryEditorDialog.vue';

  const props = defineProps<{ id: string }>();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const { loading, execute } = useStatusAsync();
  const { loading: operating, execute: executeOp } = useStatusAsync();

  const registry = ref<ArtifactRegistryResp>();
  const isEditModalOpen = ref(false);
  const isDeleteModalOpen = ref(false);
  const deleteSubmitError = ref('');

  async function fetchRegistry() {
    const projectId = projectStore.activeProjectId;
    const registryId = props.id;
    if (!projectId) {
      toast.error('请先选择项目');
      return;
    }
    try {
      await execute(async () => {
        const item = await artifactRegistryApi.get(projectId, registryId);
        if (projectStore.activeProjectId === projectId && props.id === registryId) {
          registry.value = item;
        }
      });
    } catch (error) {
      if (projectStore.activeProjectId !== projectId || props.id !== registryId) {
        return;
      }
      toast.error(error instanceof Error ? error.message : '获取制品仓库详情失败');
    }
  }

  function openEditModal() {
    isEditModalOpen.value = true;
  }

  function handleEdited(updated: ArtifactRegistryResp) {
    registry.value = updated;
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
        await artifactRegistryApi.delete(projectId, props.id);
        toast.success('已删除制品仓库');
        await router.push('/artifact-registry');
      });
    } catch (error) {
      deleteSubmitError.value = error instanceof Error ? error.message : '删除制品仓库失败';
    }
  }

  watch(
    () => [projectStore.activeProjectId, props.id] as const,
    () => {
      registry.value = undefined;
      isEditModalOpen.value = false;
      isDeleteModalOpen.value = false;
      deleteSubmitError.value = '';
      void fetchRegistry();
    },
    { immediate: true }
  );
</script>
