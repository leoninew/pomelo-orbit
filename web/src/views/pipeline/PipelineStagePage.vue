<template>
  <div class="space-y-6">
    <div class="app-toolbar-simple">
      <SearchControl
        v-model="search"
        :placeholder="t('pipeline.stage.searchPlaceholder')"
        :loading="loadStatus === 'loading'"
        @search="searchStages"
      />
      <button type="button" class="app-button-primary" :disabled="operating" @click="openCreate">
        <Plus class="size-4" />
        {{ t('pipeline.stage.create') }}
      </button>
    </div>

    <div class="app-list-surface">
      <AppLoadingState v-if="loadStatus === 'loading'" />
      <p v-else-if="loadStatus === 'error'" class="py-16 text-center text-sm text-destructive">
        {{ loadError || t('pipeline.toast.loadStageFailed') }}
      </p>
      <AppEmptyState v-else-if="stages.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table min-w-[860px]">
          <thead>
            <tr>
              <th>{{ t('common.name') }}</th>
              <th>{{ t('pipeline.fields.executionImage') }}</th>
              <th>{{ t('pipeline.fields.version') }}</th>
              <th>{{ t('pipeline.fields.description') }}</th>
              <th>{{ t('common.updatedAt') }}</th>
              <th class="w-32">{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="stage in stages" :key="stage.id">
              <td>
                <router-link
                  :to="
                    projectStore.activeProjectId
                      ? projectPath(projectStore.activeProjectId, `/pipeline-stage/${stage.id}`)
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ stage.name }}
                </router-link>
              </td>
              <td class="text-foreground">
                <AppTruncatedText :text="stage.image" class="max-w-xs" />
              </td>
              <td>
                <AppBadge>v{{ stage.version }}</AppBadge>
              </td>
              <td class="text-muted-foreground">
                <AppTruncatedText
                  :text="stage.description || t('pipeline.fields.emptyDescription')"
                  class="max-w-xs"
                />
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="stage.updated_at" />
              </td>
              <td class="app-table-actions">
                <div class="flex items-center gap-3">
                  <router-link
                    :to="
                      projectStore.activeProjectId
                        ? projectPath(projectStore.activeProjectId, `/pipeline-stage/${stage.id}`)
                        : '/projects'
                    "
                    class="app-link"
                  >
                    {{ t('pipeline.actions.detail') }}
                  </router-link>
                  <button
                    type="button"
                    class="app-link-danger"
                    :disabled="operating"
                    @click="openDelete(stage)"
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
        @change-page-size="changePageSize"
      />
    </div>

    <AppDialog v-model:open="formOpen" :title="t('pipeline.stage.createTitle')" :busy="operating">
      <form class="space-y-4" novalidate @submit.prevent="save">
        <div class="space-y-1.5">
          <label for="pipeline-stage-create-name" class="app-field-label block">
            {{ t('common.name') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="pipeline-stage-create-name"
            v-model="form.name"
            :disabled="operating"
            :class="errors.name && 'app-input-error'"
            :aria-invalid="errors.name ? 'true' : undefined"
            @input="errors.name = ''"
          />
          <p v-if="errors.name" class="app-field-error" role="alert">{{ errors.name }}</p>
        </div>
        <div class="space-y-1.5">
          <label for="pipeline-stage-create-image" class="app-field-label block">
            {{ t('pipeline.fields.executionImage') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="pipeline-stage-create-image"
            v-model="form.image"
            :disabled="operating"
            :class="errors.image && 'app-input-error'"
            :aria-invalid="errors.image ? 'true' : undefined"
            @input="errors.image = ''"
          />
          <p v-if="errors.image" class="app-field-error" role="alert">{{ errors.image }}</p>
        </div>
        <div class="space-y-1.5">
          <label for="pipeline-stage-create-description" class="app-field-label block">
            {{ t('pipeline.fields.description') }}
          </label>
          <AppTextarea
            id="pipeline-stage-create-description"
            v-model="form.description"
            :disabled="operating"
            rows="3"
          />
        </div>
        <p v-if="formError" class="app-field-error" role="alert">{{ formError }}</p>
      </form>
      <template #footer>
        <AppDialogActions :busy="operating" @cancel="formOpen = false" @confirm="save" />
      </template>
    </AppDialog>

    <AppDialog v-model:open="deleteOpen" :title="t('pipeline.stage.deleteTitle')" :busy="operating">
      <p class="text-sm text-muted-foreground">{{ t('pipeline.stage.deleteConfirm') }}</p>
      <p v-if="deleteError" class="app-field-error mt-3" role="alert">{{ deleteError }}</p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="deleteOpen = false"
          @confirm="remove"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { pipelineStageApi } from '@/api/pipeline/pipeline_stage';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { PipelineStageResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';

  const { t } = useI18n();
  const projectStore = useProjectStore();
  const router = useRouter();
  const toast = useToast();

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const operating = ref(false);
  const stages = ref<PipelineStageResp[]>([]);
  const pendingDelete = ref<PipelineStageResp>();
  const search = ref('');
  const formOpen = ref(false);
  const deleteOpen = ref(false);
  const formError = ref('');
  const deleteError = ref('');
  const form = reactive({ name: '', image: '', description: '' });
  const errors = reactive({ name: '', image: '' });
  const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));

  let loadRequestSeq = 0;
  let active = true;

  async function fetchStages() {
    const requestSeq = ++loadRequestSeq;
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      stages.value = [];
      pagination.total = 0;
      loadError.value = '';
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const response = await pipelineStageApi.list(projectId, {
        search: search.value.trim() || undefined,
        page: pagination.current,
        per_page: pagination.pageSize,
      });
      if (!active || requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      stages.value = response.items;
      pagination.total = response.total;
      loadStatus.value = 'success';
    } catch (reason) {
      if (!active || requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      const message =
        reason instanceof Error ? reason.message : t('pipeline.toast.loadStageFailed');
      loadError.value = message;
      loadStatus.value = 'error';
      toast.error(message);
    }
  }

  function searchStages() {
    pagination.current = 1;
    void fetchStages();
  }

  function goPage(page: number) {
    pagination.current = page;
    void fetchStages();
  }

  function changePageSize(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchStages();
  }

  function clearErrors() {
    Object.assign(errors, { name: '', image: '' });
    formError.value = '';
  }

  function openCreate() {
    if (operating.value) {
      return;
    }
    Object.assign(form, { name: '', image: '', description: '' });
    clearErrors();
    formOpen.value = true;
  }

  function openDelete(stage: PipelineStageResp) {
    if (operating.value) {
      return;
    }
    pendingDelete.value = stage;
    deleteError.value = '';
    deleteOpen.value = true;
  }

  async function save() {
    if (operating.value) {
      return;
    }
    Object.assign(errors, {
      name: form.name.trim() ? '' : t('pipeline.validation.stageNameRequired'),
      image: form.image.trim() ? '' : t('pipeline.validation.stageImageRequired'),
    });
    formError.value = '';
    if (Object.values(errors).some(Boolean)) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      formError.value = t('pipeline.selectProjectFirst');
      return;
    }
    operating.value = true;
    try {
      const stage = await pipelineStageApi.create(projectId, {
        name: form.name.trim(),
        image: form.image.trim(),
        script: '',
        description: form.description,
        artifacts: [],
      });
      if (!active) {
        return;
      }
      formOpen.value = false;
      toast.success(t('pipeline.toast.stageCreated'));
      await router.push(projectPath(projectId, `/pipeline-stage/${stage.id}`));
    } catch (reason) {
      if (active) {
        formError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.saveStageFailed');
      }
    } finally {
      if (active) {
        operating.value = false;
      }
    }
  }

  async function remove() {
    const stage = pendingDelete.value;
    if (!stage || operating.value) {
      return;
    }
    deleteError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      deleteError.value = t('pipeline.selectProjectFirst');
      return;
    }
    operating.value = true;
    try {
      await pipelineStageApi.delete(projectId, stage.id);
      if (!active) {
        return;
      }
      deleteOpen.value = false;
      pendingDelete.value = undefined;
      if (stages.value.length === 1 && pagination.current > 1) {
        pagination.current -= 1;
      }
      await fetchStages();
      toast.success(t('pipeline.toast.stageDeleted'));
    } catch (reason) {
      if (active) {
        deleteError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.deleteStageFailed');
      }
    } finally {
      if (active) {
        operating.value = false;
      }
    }
  }

  watch(
    () => projectStore.activeProjectId,
    () => {
      formOpen.value = false;
      deleteOpen.value = false;
      pendingDelete.value = undefined;
      clearErrors();
      deleteError.value = '';
      stages.value = [];
      pagination.current = 1;
      pagination.total = 0;
      void fetchStages();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
  });
</script>
