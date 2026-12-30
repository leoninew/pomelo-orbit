<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <DetailPageHeader :items="[]" :title="pipeline?.name || t('pipeline.detailTitle')" />
    <div class="flex flex-wrap items-center gap-2">
      <button
        v-if="pipeline && !isTemplate"
        type="button"
        class="app-button-primary"
        :disabled="operating"
        @click="emit('run')"
      >
        <Play class="size-4" />
        {{ t('pipeline.actions.run') }}
      </button>
      <button
        v-if="pipeline && isTemplate"
        type="button"
        class="app-button-primary"
        :disabled="operating"
        @click="emit('reuse')"
      >
        <CopyPlus class="size-4" />
        {{ t('pipeline.actions.reuse') }}
      </button>
      <button
        v-if="pipeline"
        type="button"
        class="app-button-danger"
        :disabled="operating"
        @click="emit('delete')"
      >
        <Trash2 class="size-4" />
        {{ t('common.delete') }}
      </button>
      <button type="button" class="app-button" @click="emit('back')">
        <ArrowLeft class="size-4" />
        {{ t('common.back') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, CopyPlus, Play, Trash2 } from '@lucide/vue';
  import { useI18n } from 'vue-i18n';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';

  defineProps<{
    pipeline?: PipelineResp;
    isTemplate: boolean;
    operating: boolean;
  }>();

  const emit = defineEmits<{
    run: [];
    reuse: [];
    delete: [];
    back: [];
  }>();

  const { t } = useI18n();
</script>
