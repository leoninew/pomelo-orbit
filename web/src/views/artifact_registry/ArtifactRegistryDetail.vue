<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="registry?.name ?? t('artifactRegistry.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="registry"
          type="button"
          class="app-button-danger"
          :disabled="operating"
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
      :title="t('artifactRegistry.basicInfo')"
      :loading="detailLoading"
      :editable="Boolean(registry)"
      :disabled="operating"
      @edit="openEditModal"
    >
      <AppEmptyState
        v-if="!projectStore.activeProjectId"
        :message="t('artifactRegistry.selectProjectFirst')"
        size="compact"
      />
      <div v-else-if="detailError" class="flex flex-col items-center gap-3 py-10 text-center">
        <p class="text-sm text-destructive" role="alert">{{ detailError }}</p>
        <button type="button" class="app-button" :disabled="detailLoading" @click="fetchRegistry">
          {{ t('common.retry') }}
        </button>
      </div>
      <dl v-else-if="registry" class="app-detail-info-grid">
        <div>
          <dt>{{ t('artifactRegistry.fields.id') }}</dt>
          <dd class="break-all">{{ registry.id }}</dd>
        </div>
        <div>
          <dt>{{ t('artifactRegistry.fields.name') }}</dt>
          <dd class="break-words">{{ registry.name }}</dd>
        </div>
        <div>
          <dt>{{ t('artifactRegistry.fields.host') }}</dt>
          <dd class="break-all">{{ registry.host }}</dd>
        </div>
        <div>
          <dt>{{ t('artifactRegistry.fields.namespace') }}</dt>
          <dd class="break-all">{{ registry.namespace || t('artifactRegistry.none') }}</dd>
        </div>
        <div>
          <dt>{{ t('artifactRegistry.fields.pushCredential') }}</dt>
          <dd class="break-words">
            <router-link
              v-if="registry.push_credential_id && projectStore.activeProjectId"
              :to="
                projectPath(
                  projectStore.activeProjectId,
                  `/repository-credential/${encodeURIComponent(registry.push_credential_id)}`
                )
              "
              class="app-link"
            >
              {{ registry.push_credential_name || registry.push_credential_id }}
            </router-link>
            <span v-else class="text-muted-foreground">
              {{ t('artifactRegistry.unconfigured') }}
            </span>
          </dd>
        </div>
        <div>
          <dt>{{ t('artifactRegistry.fields.pullCredential') }}</dt>
          <dd class="break-words">
            <router-link
              v-if="registry.pull_credential_id && projectStore.activeProjectId"
              :to="
                projectPath(
                  projectStore.activeProjectId,
                  `/repository-credential/${encodeURIComponent(registry.pull_credential_id)}`
                )
              "
              class="app-link"
            >
              {{ registry.pull_credential_name || registry.pull_credential_id }}
            </router-link>
            <span v-else class="text-muted-foreground">
              {{ t('artifactRegistry.unconfigured') }}
            </span>
          </dd>
        </div>
      </dl>
    </DetailInfoCard>

    <DetailInfoCard :title="t('artifactRegistry.artifactsTitle')">
      <template #actions>
        <SearchControl
          v-model="artifactSearch"
          :placeholder="t('artifactRegistry.artifactSearchPlaceholder')"
          :disabled="!projectStore.activeProjectId || !registry || detailLoading"
          :loading="artifactsLoading"
          class="shrink-0"
          @search="handleArtifactSearch"
        />
      </template>

      <AppEmptyState
        v-if="!projectStore.activeProjectId"
        :message="t('artifactRegistry.selectProjectFirst')"
        size="compact"
      />
      <AppLoadingState v-else-if="detailLoading" size="compact" />
      <AppEmptyState
        v-else-if="detailError || !registry"
        :message="t('artifactRegistry.artifactsEmpty')"
        size="compact"
      />
      <AppLoadingState v-else-if="artifactsLoading" size="compact" />
      <div v-else-if="artifactsError" class="flex flex-col items-center gap-3 py-12 text-center">
        <p class="text-sm text-destructive" role="alert">{{ artifactsError }}</p>
        <button
          type="button"
          class="app-button"
          :disabled="artifactsLoading"
          @click="fetchArtifacts"
        >
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState
        v-else-if="artifacts.length === 0"
        :message="t('artifactRegistry.artifactsEmpty')"
        size="compact"
      />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[1160px]">
          <colgroup>
            <col class="w-[23%]" />
            <col class="w-[30%]" />
            <col class="w-[21%]" />
            <col class="w-[13%]" />
            <col class="w-[13%]" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('artifactRegistry.fields.id') }}</th>
              <th>{{ t('artifactRegistry.fields.imageRef') }}</th>
              <th>{{ t('artifactRegistry.fields.pipelineRun') }}</th>
              <th>{{ t('artifactRegistry.fields.generatedVersion') }}</th>
              <th>{{ t('common.createdAt') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="artifact in artifacts" :key="artifact.id">
              <td class="break-all">
                <router-link
                  :to="
                    projectStore.activeProjectId
                      ? {
                          path: projectPath(
                            projectStore.activeProjectId,
                            `/artifact/${encodeURIComponent(artifact.id)}`
                          ),
                          query:
                            artifact.project_id !== projectStore.activeProjectId
                              ? { scope: 'shared' }
                              : undefined,
                        }
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ artifact.id }}
                </router-link>
              </td>
              <td class="overflow-hidden text-foreground">
                <AppTruncatedText :text="artifact.image_ref" />
              </td>
              <td class="overflow-hidden">
                <ArtifactPipelineRunLink
                  v-if="artifact.project_id === projectStore.activeProjectId"
                  :project-id="projectStore.activeProjectId ?? ''"
                  :pipeline-run-id="artifact.pipeline_run_id"
                  :pipeline-run-exists="artifact.pipeline_run_exists"
                  truncate
                />
                <AppTruncatedText
                  v-else-if="artifact.pipeline_run_id"
                  :text="artifact.pipeline_run_id"
                  class="text-muted-foreground"
                />
                <span v-else class="text-muted-foreground">-</span>
              </td>
              <td class="overflow-hidden">
                <AppTruncatedText
                  v-if="
                    artifact.project_id === projectStore.activeProjectId &&
                    artifact.generated_version_id &&
                    artifact.generated_version_label
                  "
                  :text="artifact.generated_version_label"
                  as-child
                >
                  <router-link
                    :to="
                      projectStore.activeProjectId
                        ? projectPath(
                            projectStore.activeProjectId,
                            `/version/${encodeURIComponent(artifact.generated_version_id)}`
                          )
                        : '/projects'
                    "
                    class="app-link"
                  >
                    {{ artifact.generated_version_label }}
                  </router-link>
                </AppTruncatedText>
                <AppTruncatedText
                  v-else-if="artifact.generated_version_label"
                  :text="artifact.generated_version_label"
                  class="text-muted-foreground"
                />
                <span v-else class="text-muted-foreground">-</span>
              </td>
              <td class="text-foreground">
                <AppTableTime :time="artifact.created_at" />
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        v-if="
          !detailLoading &&
          !detailError &&
          Boolean(projectStore.activeProjectId) &&
          Boolean(registry) &&
          !artifactsLoading &&
          !artifactsError &&
          artifacts.length > 0
        "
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

    <ArtifactRegistryDeleteDialog
      :open="isDeleteModalOpen"
      :registry-name="registry?.name"
      :busy="operating"
      :submit-error="deleteSubmitError"
      @update:open="handleDeleteDialogOpenChange"
      @confirm="handleDelete"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import ArtifactPipelineRunLink from '@/components/artifact/ArtifactPipelineRunLink.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import ArtifactRegistryDeleteDialog from './ArtifactRegistryDeleteDialog.vue';
  import ArtifactRegistryEditorDialog from './ArtifactRegistryEditorDialog.vue';
  import { isAbortError } from '@/utils/api-error';

  const props = defineProps<{ id: string }>();
  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const registry = ref<ArtifactRegistryResp>();
  const detailLoading = ref(false);
  const detailError = ref('');
  const operating = ref(false);
  const isEditModalOpen = ref(false);
  const isDeleteModalOpen = ref(false);
  const deleteSubmitError = ref('');

  const artifacts = ref<ArtifactResp[]>([]);
  const artifactSearch = ref('');
  const appliedArtifactSearch = ref('');
  const artifactsLoading = ref(false);
  const artifactsError = ref('');
  const artifactPagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const artifactTotalPages = computed(() =>
    Math.max(1, Math.ceil(artifactPagination.total / artifactPagination.pageSize))
  );

  let active = true;
  let detailSeq = 0;
  let artifactRequestId = 0;
  let deleteSeq = 0;
  let detailAbort: AbortController | undefined;
  let deleteAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    detailSeq += 1;
    artifactRequestId += 1;
    deleteSeq += 1;
    detailAbort?.abort();
    deleteAbort?.abort();
  });

  function clearArtifactsState() {
    artifactRequestId += 1;
    artifacts.value = [];
    artifactPagination.total = 0;
    artifactsLoading.value = false;
    artifactsError.value = '';
  }

  async function fetchRegistry() {
    const projectId = projectStore.activeProjectId;
    const registryId = props.id;
    const seq = ++detailSeq;
    detailAbort?.abort();
    detailAbort = undefined;
    if (!projectId) {
      registry.value = undefined;
      detailError.value = '';
      detailLoading.value = false;
      clearArtifactsState();
      return;
    }
    const controller = new AbortController();
    detailAbort = controller;
    detailLoading.value = true;
    detailError.value = '';
    try {
      const item = await artifactRegistryApi.get(projectId, registryId, controller.signal);
      if (
        !active ||
        seq !== detailSeq ||
        projectStore.activeProjectId !== projectId ||
        props.id !== registryId
      ) {
        return;
      }
      registry.value = item;
      void fetchArtifacts();
    } catch (error) {
      if (
        !active ||
        seq !== detailSeq ||
        projectStore.activeProjectId !== projectId ||
        props.id !== registryId ||
        isAbortError(error)
      ) {
        return;
      }
      registry.value = undefined;
      clearArtifactsState();
      detailError.value =
        error instanceof Error ? error.message : t('artifactRegistry.loadDetailFailed');
    } finally {
      if (detailAbort === controller) {
        detailAbort = undefined;
      }
      if (active && seq === detailSeq) {
        detailLoading.value = false;
      }
    }
  }

  async function fetchArtifacts() {
    const projectId = projectStore.activeProjectId;
    const registryId = props.id;
    const requestId = ++artifactRequestId;
    if (!projectId || !registry.value) {
      artifacts.value = [];
      artifactPagination.total = 0;
      artifactsLoading.value = false;
      artifactsError.value = '';
      return;
    }
    artifactsLoading.value = true;
    artifactsError.value = '';
    try {
      const resp = await artifactRegistryApi.listArtifacts(projectId, registryId, {
        page: artifactPagination.current,
        per_page: artifactPagination.pageSize,
        search: appliedArtifactSearch.value || undefined,
      });
      if (
        !active ||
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
        !active ||
        requestId !== artifactRequestId ||
        projectStore.activeProjectId !== projectId ||
        props.id !== registryId
      ) {
        return;
      }
      artifactsError.value =
        error instanceof Error ? error.message : t('artifactRegistry.loadArtifactsFailed');
    } finally {
      if (active && requestId === artifactRequestId) {
        artifactsLoading.value = false;
      }
    }
  }

  function handleArtifactSearch() {
    appliedArtifactSearch.value = artifactSearch.value.trim();
    artifactPagination.current = 1;
    void fetchArtifacts();
  }

  function goArtifactPage(page: number) {
    if (page < 1 || page > artifactTotalPages.value || page === artifactPagination.current) {
      return;
    }
    artifactPagination.current = page;
    void fetchArtifacts();
  }

  function handleArtifactPageSizeChange(pageSize: number) {
    if (pageSize === artifactPagination.pageSize) {
      return;
    }
    artifactPagination.pageSize = pageSize;
    artifactPagination.current = 1;
    void fetchArtifacts();
  }

  function goBack() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/artifact-registry') : '/projects');
  }

  function openEditModal() {
    if (operating.value || !registry.value) {
      return;
    }
    isEditModalOpen.value = true;
  }

  function handleEdited(updated: ArtifactRegistryResp) {
    registry.value = updated;
  }

  function openDeleteModal() {
    if (operating.value || !registry.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteModalOpen.value = true;
  }

  function handleDeleteDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && !operating.value) {
      isDeleteModalOpen.value = false;
      deleteSubmitError.value = '';
    }
  }

  async function handleDelete() {
    if (operating.value) {
      return;
    }
    deleteSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    const registryId = props.id;
    if (!projectId) {
      deleteSubmitError.value = t('artifactRegistry.selectProjectFirst');
      return;
    }
    const seq = ++deleteSeq;
    deleteAbort?.abort();
    const controller = new AbortController();
    deleteAbort = controller;
    operating.value = true;
    try {
      await artifactRegistryApi.delete(projectId, registryId, controller.signal);
      if (
        !active ||
        seq !== deleteSeq ||
        projectStore.activeProjectId !== projectId ||
        props.id !== registryId
      ) {
        return;
      }
      isDeleteModalOpen.value = false;
      deleteSubmitError.value = '';
      toast.success(t('artifactRegistry.deleted'));
      await router.push(projectPath(projectId, '/artifact-registry'));
    } catch (error) {
      if (
        active &&
        seq === deleteSeq &&
        projectStore.activeProjectId === projectId &&
        props.id === registryId &&
        !isAbortError(error)
      ) {
        deleteSubmitError.value =
          error instanceof Error ? error.message : t('artifactRegistry.deleteFailed');
      }
    } finally {
      if (deleteAbort === controller) {
        deleteAbort = undefined;
      }
      if (active && seq === deleteSeq) {
        operating.value = false;
      }
    }
  }

  watch(
    () => [projectStore.activeProjectId, props.id] as const,
    () => {
      deleteSeq += 1;
      deleteAbort?.abort();
      deleteAbort = undefined;
      operating.value = false;
      registry.value = undefined;
      detailError.value = '';
      isEditModalOpen.value = false;
      isDeleteModalOpen.value = false;
      deleteSubmitError.value = '';
      artifactSearch.value = '';
      appliedArtifactSearch.value = '';
      artifactPagination.current = 1;
      clearArtifactsState();
      void fetchRegistry();
    },
    { immediate: true }
  );
</script>
