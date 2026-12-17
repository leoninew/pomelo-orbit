<template>
  <DetailInfoCard title="制品声明">
    <template #actions>
      <button class="app-button-primary" :disabled="isBusy" @click="openArtifact()">
        <Plus class="size-4" />
        添加制品
      </button>
    </template>
    <AppEmptyState v-if="artifacts.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table min-w-[720px]">
        <thead>
          <tr>
            <th>名称</th>
            <th>收集器</th>
            <th>引用或命令</th>
            <th class="w-28">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(artifact, index) in artifacts" :key="artifact.name">
            <td class="text-foreground">{{ artifact.name }}</td>
            <td>
              <AppBadge>{{ artifact.collector }}</AppBadge>
            </td>
            <td class="text-muted-foreground">
              <AppTruncatedText
                :text="artifact.collector === 'command' ? artifact.command : artifact.reference"
                class="max-w-xl"
              />
            </td>
            <td class="app-table-actions">
              <div class="flex items-center gap-3">
                <button class="app-link" :disabled="isBusy" @click="openArtifact(index)">
                  编辑
                </button>
                <button class="app-link-danger" :disabled="isBusy" @click="removeArtifact(index)">
                  删除
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </DetailInfoCard>

  <AppDialog
    :open="artifactOpen"
    :title="artifactIndex === -1 ? '添加制品' : '编辑制品'"
    width-class="w-[min(600px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" @submit.prevent="saveArtifact">
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-1.5">
          <label for="stage-artifact-name" class="app-field-label">
            名称
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="stage-artifact-name"
            v-model="artifactForm.name"
            :disabled="isBusy"
            :class="artifactErrors.name && 'app-input-error'"
            :aria-invalid="artifactErrors.name ? 'true' : undefined"
            @input="artifactErrors.name = ''"
          />
          <p v-if="artifactErrors.name" class="app-field-error" role="alert">
            {{ artifactErrors.name }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label">
            收集器
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            :model-value="artifactForm.collector"
            :options="artifactCollectors"
            :disabled="isBusy"
            :invalid="Boolean(artifactErrors.collector)"
            @update:model-value="changeArtifactCollector"
          />
          <p v-if="artifactErrors.collector" class="app-field-error" role="alert">
            {{ artifactErrors.collector }}
          </p>
        </div>
      </div>
      <div v-if="artifactForm.collector === 'command'" class="space-y-4">
        <div class="space-y-1.5">
          <label for="stage-artifact-command" class="app-field-label">
            命令
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="stage-artifact-command"
            v-model="artifactForm.command"
            :disabled="isBusy"
            :class="artifactErrors.command && 'app-input-error'"
            :aria-invalid="artifactErrors.command ? 'true' : undefined"
            @input="artifactErrors.command = ''"
          />
          <p v-if="artifactErrors.command" class="app-field-error" role="alert">
            {{ artifactErrors.command }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label">
            输出格式
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            :model-value="artifactForm.format"
            :options="artifactFormats"
            :disabled="isBusy"
            :invalid="Boolean(artifactErrors.format)"
            @update:model-value="changeArtifactFormat"
          />
          <p v-if="artifactErrors.format" class="app-field-error" role="alert">
            {{ artifactErrors.format }}
          </p>
        </div>
      </div>
      <div v-else class="space-y-1.5">
        <label for="stage-artifact-reference" class="app-field-label">
          引用
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="stage-artifact-reference"
          v-model="artifactForm.reference"
          :disabled="isBusy"
          :class="artifactErrors.reference && 'app-input-error'"
          :aria-invalid="artifactErrors.reference ? 'true' : undefined"
          @input="artifactErrors.reference = ''"
        />
        <p v-if="artifactErrors.reference" class="app-field-error" role="alert">
          {{ artifactErrors.reference }}
        </p>
      </div>
      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
    </form>
    <template #footer>
      <AppDialogActions :busy="isBusy" @cancel="closeArtifact" @confirm="saveArtifact" />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { pipelineStageApi } from '@/api/pipeline/pipeline_stage';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import SelectControl, { type SelectOptionValue } from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type {
    ArtifactConfigReq,
    ArtifactConfigResp,
    PipelineStageResp,
  } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';

  type ArtifactError = 'name' | 'collector' | 'reference' | 'command' | 'format';

  const props = withDefaults(
    defineProps<{
      projectId: string | null;
      stageId: string;
      artifacts: ArtifactConfigResp[];
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:busy': [busy: boolean];
    saved: [stage: PipelineStageResp];
  }>();

  const toast = useToast();
  const saving = ref(false);
  const artifactOpen = ref(false);
  const artifactIndex = ref(-1);
  const submitError = ref('');
  const artifactForm = reactive<ArtifactConfigReq>({
    name: '',
    collector: 'docker_image',
    reference: '',
    command: '',
    format: '',
  });
  const artifactErrors = reactive<Record<ArtifactError, string>>({
    name: '',
    collector: '',
    reference: '',
    command: '',
    format: '',
  });
  const artifactCollectors = ['docker_image', 'file', 'command'];
  const artifactFormats = ['text', 'git_object_id'];
  let active = true;

  const isBusy = computed(() => props.busy || saving.value);

  function clearArtifactErrors() {
    for (const key of Object.keys(artifactErrors) as ArtifactError[]) {
      artifactErrors[key] = '';
    }
    submitError.value = '';
  }

  function openArtifact(index = -1) {
    if (isBusy.value) {
      return;
    }
    artifactIndex.value = index;
    const target = index === -1 ? undefined : props.artifacts[index];
    Object.assign(
      artifactForm,
      target
        ? {
            name: target.name,
            collector: target.collector,
            reference: target.reference,
            command: target.command,
            format: target.format,
          }
        : { name: '', collector: 'docker_image', reference: '', command: '', format: '' }
    );
    clearArtifactErrors();
    artifactOpen.value = true;
  }

  function closeArtifact() {
    if (isBusy.value) {
      return;
    }
    artifactOpen.value = false;
    clearArtifactErrors();
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      closeArtifact();
      return;
    }
    artifactOpen.value = true;
  }

  function changeArtifactCollector(value: SelectOptionValue) {
    artifactForm.collector = String(value || '');
    artifactForm.reference = '';
    artifactForm.command = '';
    artifactForm.format = '';
    clearArtifactErrors();
  }

  function changeArtifactFormat(value: SelectOptionValue) {
    artifactForm.format = String(value || '');
    artifactErrors.format = '';
  }

  function normalizedArtifact(): ArtifactConfigReq {
    return {
      name: artifactForm.name.trim(),
      collector: artifactForm.collector,
      reference: artifactForm.collector === 'command' ? '' : artifactForm.reference.trim(),
      command: artifactForm.collector === 'command' ? artifactForm.command.trim() : '',
      format: artifactForm.collector === 'command' ? artifactForm.format : '',
    };
  }

  function toArtifactRequest(item: ArtifactConfigResp): ArtifactConfigReq {
    return {
      name: item.name,
      collector: item.collector,
      reference: item.reference,
      command: item.command,
      format: item.format,
    };
  }

  async function saveArtifact() {
    if (isBusy.value) {
      return;
    }
    clearArtifactErrors();
    const trimmedName = artifactForm.name.trim();
    if (!trimmedName) {
      artifactErrors.name = '请输入制品名称';
    } else if (
      props.artifacts.some(
        (item, index) => index !== artifactIndex.value && item.name.trim() === trimmedName
      )
    ) {
      artifactErrors.name = '制品名称已存在';
    }
    if (!artifactCollectors.includes(artifactForm.collector)) {
      artifactErrors.collector = '请选择收集器';
    }
    if (artifactForm.collector === 'command' && !artifactForm.command.trim()) {
      artifactErrors.command = '请输入制品命令';
    }
    if (artifactForm.collector === 'command' && !artifactForm.format) {
      artifactErrors.format = '请选择输出格式';
    }
    if (artifactForm.collector !== 'command' && !artifactForm.reference.trim()) {
      artifactErrors.reference = '请输入制品引用';
    }
    if (Object.values(artifactErrors).some(Boolean)) {
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      submitError.value = '请先选择项目';
      return;
    }
    const artifact = normalizedArtifact();
    const nextArtifacts =
      artifactIndex.value === -1
        ? [...props.artifacts.map(toArtifactRequest), artifact]
        : props.artifacts.map((item, index) =>
            index === artifactIndex.value ? artifact : toArtifactRequest(item)
          );
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await pipelineStageApi.update(projectId, props.stageId, {
        artifacts: { items: nextArtifacts },
      });
      if (!active) {
        return;
      }
      artifactOpen.value = false;
      clearArtifactErrors();
      emit('saved', updated);
      toast.success('制品声明已保存');
    } catch (reason) {
      if (active) {
        submitError.value = reason instanceof Error ? reason.message : '保存制品声明失败';
      }
    } finally {
      if (active) {
        saving.value = false;
        emit('update:busy', false);
      }
    }
  }

  async function removeArtifact(index: number) {
    if (isBusy.value) {
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      toast.error('请先选择项目');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await pipelineStageApi.update(projectId, props.stageId, {
        artifacts: {
          items: props.artifacts
            .filter((_, itemIndex) => itemIndex !== index)
            .map(toArtifactRequest),
        },
      });
      if (!active) {
        return;
      }
      emit('saved', updated);
      toast.success('制品声明已删除');
    } catch (reason) {
      if (active) {
        toast.error(reason instanceof Error ? reason.message : '删除制品声明失败');
      }
    } finally {
      if (active) {
        saving.value = false;
        emit('update:busy', false);
      }
    }
  }

  watch(
    () => [props.projectId, props.stageId] as const,
    () => {
      artifactOpen.value = false;
      clearArtifactErrors();
    }
  );

  onUnmounted(() => {
    active = false;
  });
</script>
