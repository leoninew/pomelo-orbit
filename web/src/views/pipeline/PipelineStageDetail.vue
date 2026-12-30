<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="stage?.name || t('pipeline.stage.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="stage"
          type="button"
          class="app-button-danger"
          :disabled="operating"
          @click="openDelete"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button" @click="goBack">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loadStatus === 'loading'" size="section" />
    <p v-else-if="loadStatus === 'error'" class="py-16 text-center text-sm text-destructive">
      {{ loadError || t('pipeline.toast.loadStageFailed') }}
    </p>

    <template v-else-if="stage">
      <DetailInfoCard
        :title="t('pipeline.sections.basic')"
        editable
        :disabled="operating"
        @edit="openBasicEdit"
      >
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('common.name') }}</dt>
            <dd>{{ stage.name }}</dd>
          </div>
          <div class="sm:col-span-2">
            <dt>{{ t('pipeline.fields.executionImage') }}</dt>
            <dd class="break-all">{{ stage.image }}</dd>
          </div>
          <div>
            <dt>{{ t('pipeline.fields.version') }}</dt>
            <dd>v{{ stage.version }}</dd>
          </div>
          <div class="sm:col-span-2">
            <dt>{{ t('pipeline.fields.description') }}</dt>
            <dd class="whitespace-pre-wrap">
              {{ stage.description || t('pipeline.fields.emptyDescription') }}
            </dd>
          </div>
          <div>
            <dt>{{ t('common.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(stage.created_at) }}</dd>
          </div>
          <div>
            <dt>{{ t('common.updatedAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(stage.updated_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard
        :title="t('pipeline.sections.script')"
        editable
        :disabled="operating"
        @edit="openScriptEdit"
      >
        <template #actions>
          <button
            v-if="stage.script"
            type="button"
            class="app-button"
            :disabled="operating"
            @click="copyScript"
          >
            <Copy class="size-4" />
            {{ t('common.copy') }}
          </button>
        </template>
        <div v-if="stage.script" class="pt-4">
          <MonacoEditor
            :model-value="stage.script"
            language="shell"
            height="200px"
            :readonly="true"
          />
        </div>
        <div v-else class="px-5 py-10 text-center text-sm text-muted-foreground">
          {{ t('pipeline.stage.noScript') }}
        </div>
      </DetailInfoCard>

      <StageArtifactsCard
        :project-id="projectStore.activeProjectId"
        :stage-id="stageId"
        :artifacts="stage.artifacts"
        :busy="operating"
        @update:busy="artifactsBusy = $event"
        @saved="stage = $event"
      />
    </template>

    <AppDialog v-model:open="basicOpen" :title="t('pipeline.stage.editTitle')" :busy="operating">
      <form class="space-y-4" novalidate @submit.prevent="saveBasic">
        <div class="space-y-1.5">
          <label for="pipeline-stage-basic-name" class="app-field-label block">
            {{ t('common.name') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="pipeline-stage-basic-name"
            v-model="basicForm.name"
            :disabled="operating"
            :class="basicErrors.name && 'app-input-error'"
            :aria-invalid="basicErrors.name ? 'true' : undefined"
            @input="basicErrors.name = ''"
          />
          <p v-if="basicErrors.name" class="app-field-error" role="alert">{{ basicErrors.name }}</p>
        </div>
        <div class="space-y-1.5">
          <label for="pipeline-stage-basic-image" class="app-field-label block">
            {{ t('pipeline.fields.executionImage') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="pipeline-stage-basic-image"
            v-model="basicForm.image"
            :disabled="operating"
            :class="basicErrors.image && 'app-input-error'"
            :aria-invalid="basicErrors.image ? 'true' : undefined"
            @input="basicErrors.image = ''"
          />
          <p v-if="basicErrors.image" class="app-field-error" role="alert">
            {{ basicErrors.image }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label for="pipeline-stage-basic-description" class="app-field-label block">
            {{ t('pipeline.fields.description') }}
          </label>
          <AppTextarea
            id="pipeline-stage-basic-description"
            v-model="basicForm.description"
            :disabled="operating"
            rows="3"
          />
        </div>
        <p v-if="basicSubmitError" class="app-field-error" role="alert">{{ basicSubmitError }}</p>
      </form>
      <template #footer>
        <AppDialogActions :busy="operating" @cancel="basicOpen = false" @confirm="saveBasic" />
      </template>
    </AppDialog>

    <StageScriptDrawer
      v-model:open="scriptOpen"
      :project-id="projectStore.activeProjectId"
      :stage-id="stageId"
      :script="stage?.script || ''"
      :busy="operating"
      @update:busy="scriptBusy = $event"
      @saved="stage = $event"
    />

    <AppDialog v-model:open="deleteOpen" :title="t('pipeline.stage.deleteTitle')" :busy="operating">
      <p class="text-sm text-muted-foreground">{{ t('pipeline.stage.deleteConfirm') }}</p>
      <p v-if="deleteError" class="app-field-error mt-3" role="alert">{{ deleteError }}</p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="deleteOpen = false"
          @confirm="removeStage"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Copy, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { pipelineStageApi } from '@/api/pipeline/pipeline_stage';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import MonacoEditor from '@/components/ui/MonacoEditor.vue';
  import { useToast } from '@/composables/useToast';
  import type { PipelineStageResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';
  import StageArtifactsCard from './components/StageArtifactsCard.vue';
  import StageScriptDrawer from './components/StageScriptDrawer.vue';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const stageId = computed(() => String(route.params.id || ''));
  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const localSaving = ref(false);
  const scriptBusy = ref(false);
  const artifactsBusy = ref(false);
  const operating = computed(() => localSaving.value || scriptBusy.value || artifactsBusy.value);

  const stage = ref<PipelineStageResp>();
  const basicOpen = ref(false);
  const scriptOpen = ref(false);
  const deleteOpen = ref(false);
  const basicSubmitError = ref('');
  const deleteError = ref('');
  const basicForm = reactive({ name: '', image: '', description: '' });
  const basicErrors = reactive({ name: '', image: '' });

  let loadRequestSeq = 0;
  let active = true;

  function closeOverlays() {
    basicOpen.value = false;
    scriptOpen.value = false;
    deleteOpen.value = false;
    basicSubmitError.value = '';
    deleteError.value = '';
    Object.assign(basicErrors, { name: '', image: '' });
  }

  async function fetchStage() {
    const requestSeq = ++loadRequestSeq;
    const projectId = projectStore.activeProjectId;
    const currentStageId = stageId.value;
    if (!projectId || !currentStageId) {
      stage.value = undefined;
      loadError.value = '';
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const data = await pipelineStageApi.get(projectId, currentStageId);
      if (
        !active ||
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        stageId.value !== currentStageId
      ) {
        return;
      }
      stage.value = data;
      loadStatus.value = 'success';
    } catch (reason) {
      if (
        !active ||
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        stageId.value !== currentStageId
      ) {
        return;
      }
      const message =
        reason instanceof Error ? reason.message : t('pipeline.toast.loadStageFailed');
      loadError.value = message;
      loadStatus.value = 'error';
      toast.error(message);
    }
  }

  function openBasicEdit() {
    if (!stage.value || operating.value) {
      return;
    }
    Object.assign(basicForm, {
      name: stage.value.name,
      image: stage.value.image,
      description: stage.value.description,
    });
    Object.assign(basicErrors, { name: '', image: '' });
    basicSubmitError.value = '';
    basicOpen.value = true;
  }

  async function saveBasic() {
    if (operating.value) {
      return;
    }
    basicErrors.name = basicForm.name.trim() ? '' : t('pipeline.validation.stageNameRequired');
    basicErrors.image = basicForm.image.trim() ? '' : t('pipeline.validation.stageImageRequired');
    basicSubmitError.value = '';
    if (basicErrors.name || basicErrors.image) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      basicSubmitError.value = t('pipeline.selectProjectFirst');
      return;
    }
    localSaving.value = true;
    try {
      const updated = await pipelineStageApi.update(projectId, stageId.value, {
        name: basicForm.name.trim(),
        image: basicForm.image.trim(),
        description: basicForm.description,
      });
      if (!active) {
        return;
      }
      stage.value = updated;
      basicOpen.value = false;
      toast.success(t('pipeline.toast.stageSaved'));
    } catch (reason) {
      if (active) {
        basicSubmitError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.saveStageFailed');
      }
    } finally {
      if (active) {
        localSaving.value = false;
      }
    }
  }

  function openScriptEdit() {
    if (operating.value) {
      return;
    }
    scriptOpen.value = true;
  }

  async function copyScript() {
    if (!stage.value || operating.value) {
      return;
    }
    try {
      await navigator.clipboard.writeText(stage.value.script);
      toast.success(t('pipeline.toast.scriptCopied'));
    } catch (reason) {
      toast.error(reason instanceof Error ? reason.message : t('pipeline.toast.copyScriptFailed'));
    }
  }

  function openDelete() {
    if (operating.value) {
      return;
    }
    deleteError.value = '';
    deleteOpen.value = true;
  }

  function goBack() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/pipeline-stage') : '/projects');
  }

  async function removeStage() {
    if (operating.value) {
      return;
    }
    deleteError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      deleteError.value = t('pipeline.selectProjectFirst');
      return;
    }
    localSaving.value = true;
    try {
      await pipelineStageApi.delete(projectId, stageId.value);
      if (!active) {
        return;
      }
      deleteOpen.value = false;
      toast.success(t('pipeline.toast.stageDeleted'));
      await router.replace(projectPath(projectId, '/pipeline-stage'));
    } catch (reason) {
      if (active) {
        deleteError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.deleteStageFailed');
      }
    } finally {
      if (active) {
        localSaving.value = false;
      }
    }
  }

  watch(
    () => [stageId.value, projectStore.activeProjectId] as const,
    () => {
      closeOverlays();
      stage.value = undefined;
      void fetchStage();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
  });
</script>
