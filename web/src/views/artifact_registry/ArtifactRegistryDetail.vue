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

    <DetailInfoCard title="制品记录">
      <template #actions>
        <SearchControl
          v-model="artifactSearch"
          placeholder="搜索镜像名/Tag/地址"
          :disabled="!projectStore.activeProjectId"
          :loading="artifactsLoading"
          class="shrink-0"
          @search="handleArtifactSearch"
        />
      </template>

      <AppEmptyState v-if="!projectStore.activeProjectId" message="请先选择项目" size="compact" />
      <AppLoadingState v-else-if="artifactsLoading" size="compact" />
      <p v-else-if="artifactsError" class="py-12 text-center text-sm text-destructive" role="alert">
        {{ artifactsError }}
      </p>
      <AppEmptyState
        v-else-if="artifacts.length === 0"
        message="当前项目暂无制品记录"
        size="compact"
      />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[1160px]">
          <colgroup>
            <col class="w-[22%]" />
            <col class="w-[24%]" />
            <col class="w-[15%]" />
            <col class="w-[17%]" />
            <col class="w-[10%]" />
            <col class="w-[12%]" />
          </colgroup>
          <thead>
            <tr>
              <th>ID</th>
              <th>镜像地址</th>
              <th>阶段 / 名称</th>
              <th>来源运行</th>
              <th>生成版本</th>
              <th>创建时间</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="artifact in artifacts" :key="artifact.id">
              <td class="break-all font-mono text-sm">
                <router-link :to="`/artifact/${artifact.id}`" class="app-link">
                  {{ artifact.id }}
                </router-link>
              </td>
              <td class="overflow-hidden text-foreground">
                <AppTruncatedText :text="artifact.image_ref" />
              </td>
              <td class="overflow-hidden text-foreground">
                <AppTruncatedText :text="`${artifact.stage_name} / ${artifact.name}`" />
              </td>
              <td class="overflow-hidden">
                <AppTruncatedText
                  v-if="artifact.pipeline_run_exists"
                  :text="artifact.pipeline_run_id"
                  as-child
                >
                  <router-link
                    :to="`/pipeline-run/${artifact.pipeline_run_id}`"
                    class="app-link font-mono"
                  >
                    {{ artifact.pipeline_run_id }}
                  </router-link>
                </AppTruncatedText>
                <div v-else class="flex items-center gap-1.5 min-w-0">
                  <AppTruncatedText
                    :text="artifact.pipeline_run_id"
                    class="min-w-0 font-mono text-muted-foreground"
                  />
                  <AppBadge class="shrink-0">已删除</AppBadge>
                </div>
              </td>
              <td class="overflow-hidden">
                <AppTruncatedText
                  v-if="artifact.generated_version_id && artifact.generated_version_label"
                  :text="artifact.generated_version_label"
                  as-child
                >
                  <router-link :to="`/version/${artifact.generated_version_id}`" class="app-link">
                    {{ artifact.generated_version_label }}
                  </router-link>
                </AppTruncatedText>
                <span v-else class="text-muted-foreground">—</span>
              </td>
              <td class="text-foreground">
                <AppTableTime :time="artifact.created_at" />
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        v-if="!artifactsLoading && !artifactsError"
        :current="artifactPagination.current"
        :page-size="artifactPagination.pageSize"
        :total="artifactPagination.total"
        :total-pages="artifactTotalPages"
        @change-page="goArtifactPage"
        @change-page-size="handleArtifactPageSizeChange"
      />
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
  import { computed, reactive, ref, watch } from 'vue';
  import { useRouter } from 'vue-router';
  import { artifactApi } from '@/api/artifact/artifact';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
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

  const artifacts = ref<ArtifactResp[]>([]);
  const artifactSearch = ref('');
  const artifactsLoading = ref(false);
  const artifactsError = ref('');
  const artifactPagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const artifactTotalPages = computed(() =>
    Math.ceil(artifactPagination.total / artifactPagination.pageSize)
  );
  let artifactRequestId = 0;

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

  async function fetchArtifacts() {
    const projectId = projectStore.activeProjectId;
    const registryId = props.id;
    const requestId = ++artifactRequestId;
    if (!projectId) {
      artifacts.value = [];
      artifactPagination.total = 0;
      artifactsLoading.value = false;
      artifactsError.value = '';
      return;
    }
    artifactsLoading.value = true;
    artifactsError.value = '';
    try {
      const resp = await artifactApi.list(projectId, {
        page: artifactPagination.current,
        per_page: artifactPagination.pageSize,
        artifact_registry_id: registryId,
        search: artifactSearch.value.trim() || undefined,
      });
      if (
        requestId !== artifactRequestId ||
        projectStore.activeProjectId !== projectId ||
        props.id !== registryId
      ) {
        return;
      }
      artifacts.value = resp.items;
      artifactPagination.total = resp.total;
    } catch (error) {
      if (
        requestId !== artifactRequestId ||
        projectStore.activeProjectId !== projectId ||
        props.id !== registryId
      ) {
        return;
      }
      artifactsError.value = error instanceof Error ? error.message : '获取制品记录失败';
    } finally {
      if (requestId === artifactRequestId) {
        artifactsLoading.value = false;
      }
    }
  }

  function handleArtifactSearch() {
    artifactPagination.current = 1;
    void fetchArtifacts();
  }

  function goArtifactPage(page: number) {
    artifactPagination.current = page;
    void fetchArtifacts();
  }

  function handleArtifactPageSizeChange(pageSize: number) {
    artifactPagination.pageSize = pageSize;
    artifactPagination.current = 1;
    void fetchArtifacts();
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
      artifactSearch.value = '';
      artifacts.value = [];
      artifactsError.value = '';
      artifactPagination.current = 1;
      artifactPagination.total = 0;
      void fetchRegistry();
      void fetchArtifacts();
    },
    { immediate: true }
  );
</script>
