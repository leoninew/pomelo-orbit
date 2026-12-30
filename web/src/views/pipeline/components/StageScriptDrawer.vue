<template>
  <AppDrawer
    :open="open"
    :title="t('pipeline.stage.editScriptTitle')"
    width-class="w-[min(960px,100vw)]"
    body-class="min-h-0 flex-1 overflow-hidden p-0"
    @update:open="handleOpenChange"
  >
    <form class="flex h-full min-h-0 flex-col gap-3 p-6" novalidate @submit.prevent="submit">
      <div class="min-h-0 flex-1">
        <MonacoEditor v-model="draftScript" language="shell" height="100%" />
      </div>
      <p v-if="submitError" class="app-field-error shrink-0" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions :busy="isBusy" @cancel="close" @confirm="submit" />
    </template>
  </AppDrawer>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { pipelineStageApi } from '@/api/pipeline/pipeline_stage';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppDrawer from '@/components/ui/AppDrawer.vue';
  import MonacoEditor from '@/components/ui/MonacoEditor.vue';
  import { useToast } from '@/composables/useToast';
  import type { PipelineStageResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      stageId: string;
      script: string;
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:busy': [busy: boolean];
    saved: [stage: PipelineStageResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const saving = ref(false);
  const draftScript = ref('');
  const submitError = ref('');
  let active = true;

  const isBusy = computed(() => props.busy || saving.value);

  watch(
    () => [props.open, props.stageId, props.projectId] as const,
    ([open]) => {
      submitError.value = '';
      if (open) {
        draftScript.value = props.script;
      }
    },
    { immediate: true }
  );

  function close() {
    if (isBusy.value) {
      return;
    }
    submitError.value = '';
    emit('update:open', false);
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      close();
      return;
    }
    emit('update:open', true);
  }

  async function submit() {
    if (isBusy.value) {
      return;
    }
    submitError.value = '';
    const projectId = props.projectId;
    if (!projectId) {
      submitError.value = t('pipeline.selectProjectFirst');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await pipelineStageApi.update(projectId, props.stageId, {
        script: draftScript.value.trim(),
      });
      if (!active) {
        return;
      }
      emit('saved', updated);
      emit('update:open', false);
      toast.success(t('pipeline.toast.scriptSaved'));
    } catch (reason) {
      if (active) {
        submitError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.saveScriptFailed');
      }
    } finally {
      if (active) {
        saving.value = false;
        emit('update:busy', false);
      }
    }
  }

  onUnmounted(() => {
    active = false;
  });
</script>
