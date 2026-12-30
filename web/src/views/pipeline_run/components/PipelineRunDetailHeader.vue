<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <DetailPageHeader :items="[]" :title="t('pipelineRun.detailTitle')" />
    <div class="flex flex-wrap items-center gap-2">
      <button
        v-if="run?.status === 'faulted'"
        type="button"
        :disabled="retrying || deleting"
        class="app-button-primary"
        @click="emit('retry')"
      >
        <RotateCcw class="size-4" />
        {{ t('pipelineRun.retry') }}
      </button>
      <button
        v-if="run && !isComplete(run.status)"
        type="button"
        :disabled="canceling"
        class="app-button-destructive"
        @click="emit('cancel')"
      >
        <X class="size-4" />
        {{ t('common.cancel') }}
      </button>
      <button
        v-if="run && isComplete(run.status)"
        type="button"
        :disabled="deleting || retrying"
        class="app-button-danger"
        @click="emit('delete')"
      >
        <Trash2 class="size-4" />
        {{ t('common.delete') }}
      </button>
      <button
        v-if="run && !isComplete(run.status)"
        type="button"
        class="app-button"
        :aria-pressed="isPolling"
        @click="emit('toggle-polling')"
      >
        <Loader2 class="size-4" :class="isPolling ? 'animate-spin' : ''" />
        {{ isPolling ? t('pipelineRun.autoRefreshing') : t('pipelineRun.refreshPaused') }}
      </button>
      <button
        v-if="canReadAssistant && run && run.id === runId"
        type="button"
        class="app-button"
        @click="emit('investigate', run)"
      >
        {{ t('assistant.investigateWithAI') }}
      </button>
      <button type="button" class="app-button" @click="emit('back')">
        <ArrowLeft class="size-4" />
        {{ t('common.back') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Loader2, RotateCcw, Trash2, X } from '@lucide/vue';
  import { useI18n } from 'vue-i18n';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import type { PipelineRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
  import { isComplete } from '@/utils/status';

  defineProps<{
    run?: PipelineRunResp;
    runId: string;
    retrying: boolean;
    canceling: boolean;
    deleting: boolean;
    isPolling: boolean;
    canReadAssistant: boolean;
  }>();

  const emit = defineEmits<{
    retry: [];
    cancel: [];
    delete: [];
    'toggle-polling': [];
    investigate: [run: PipelineRunResp];
    back: [];
  }>();

  const { t } = useI18n();
</script>
