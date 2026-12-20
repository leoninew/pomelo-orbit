<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="stage?.name || '阶段详情'" />
      <div class="flex flex-wrap items-center gap-2">
        <button v-if="stage" class="app-button-danger" :disabled="operating" @click="openDelete">
          <Trash2 class="size-4" />
          删除
        </button>
        <button class="app-button" @click="goBack">
          <ArrowLeft class="size-4" />
          返回
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loadStatus === 'loading'" size="section" />
    <p v-else-if="loadStatus === 'error'" class="py-16 text-center text-sm text-destructive">
      {{ loadError || '加载阶段失败' }}
    </p>

    <template v-else-if="stage">
      <DetailInfoCard title="基本信息" editable :disabled="operating" @edit="openBasicEdit">
        <dl class="app-detail-info-grid">
          <div>
            <dt>名称</dt>
            <dd>{{ stage.name }}</dd>
          </div>
          <div class="sm:col-span-2">
            <dt>执行镜像</dt>
            <dd class="break-all">{{ stage.image }}</dd>
          </div>
          <div>
            <dt>版本</dt>
            <dd>v{{ stage.version }}</dd>
          </div>
          <div class="sm:col-span-2">
            <dt>说明</dt>
            <dd class="whitespace-pre-wrap">{{ stage.description || '未填写' }}</dd>
          </div>
          <div>
            <dt>创建时间</dt>
            <dd class="text-muted-foreground">{{ formatTime(stage.created_at) }}</dd>
          </div>
          <div>
            <dt>更新时间</dt>
            <dd class="text-muted-foreground">{{ formatTime(stage.updated_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard title="脚本" editable :disabled="operating" @edit="openScriptEdit">
        <template #actions>
          <button v-if="stage.script" class="app-button" :disabled="operating" @click="copyScript">
            <Copy class="size-4" />
            复制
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
        <div v-else class="px-5 py-10 text-center text-sm text-muted-foreground">暂无脚本</div>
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

    <AppDialog v-model:open="basicOpen" title="编辑阶段">
      <form class="space-y-4" @submit.prevent="saveBasic">
        <div class="space-y-1.5">
          <label for="pipeline-stage-basic-name" class="app-field-label">
            名称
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
          <label for="pipeline-stage-basic-image" class="app-field-label">
            执行镜像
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
          <label for="pipeline-stage-basic-description" class="app-field-label">说明</label>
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

    <AppDialog v-model:open="deleteOpen" title="删除阶段">
      <p class="text-sm text-muted-foreground">删除不会影响已引入到流水线的阶段或历史执行记录。</p>
      <p v-if="deleteError" class="app-field-error mt-3" role="alert">{{ deleteError }}</p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          confirm-label="删除"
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
      const message = reason instanceof Error ? reason.message : '加载阶段失败';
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
    basicErrors.name = basicForm.name.trim() ? '' : '请输入阶段名称';
    basicErrors.image = basicForm.image.trim() ? '' : '请输入执行镜像';
    basicSubmitError.value = '';
    if (basicErrors.name || basicErrors.image) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      basicSubmitError.value = '请先选择项目';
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
      toast.success('阶段已保存');
    } catch (reason) {
      if (active) {
        basicSubmitError.value = reason instanceof Error ? reason.message : '保存阶段失败';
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
      toast.success('脚本已复制到剪贴板');
    } catch (reason) {
      toast.error(reason instanceof Error ? reason.message : '复制脚本失败');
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
      deleteError.value = '请先选择项目';
      return;
    }
    localSaving.value = true;
    try {
      await pipelineStageApi.delete(projectId, stageId.value);
      if (!active) {
        return;
      }
      deleteOpen.value = false;
      toast.success('阶段已删除');
      await router.replace(projectPath(projectId, '/pipeline-stage'));
    } catch (reason) {
      if (active) {
        deleteError.value = reason instanceof Error ? reason.message : '删除阶段失败';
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
