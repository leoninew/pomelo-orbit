<template>
  <div
    class="pipeline-stage-node relative min-w-[160px] overflow-hidden rounded-lg border border-border bg-card py-3.5 pl-5 pr-4 transition-colors"
    :class="[
      isClickable ? 'cursor-pointer hover:border-primary' : '',
      isRunning ? 'animate-pulse motion-reduce:animate-none' : '',
    ]"
  >
    <span
      class="absolute inset-y-0 left-0 w-1"
      :style="{ backgroundColor: textColor }"
      aria-hidden="true"
    />
    <div class="space-y-1.5">
      <div class="flex items-center justify-between gap-2">
        <h4 class="text-sm font-medium text-foreground">{{ stage.name }}</h4>
        <span
          v-if="status"
          class="inline-block size-2 shrink-0 rounded-full"
          :style="{ backgroundColor: textColor }"
        ></span>
      </div>
      <div class="text-sm font-normal text-muted-foreground">
        <p>{{ stage.image }}</p>
      </div>
      <div v-if="status" class="text-sm font-normal" :style="{ color: textColor }">
        {{ statusText }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';
  import type { PipelineStageRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_stage_run';
  import type { SnapshotStageResp } from '@/gen/proto/orbit/v1/pipeline/snapshot';
  import { statusColor } from '@/utils/status';

  interface Props {
    data: {
      stage: SnapshotStageResp;
      status?: string;
      stageRun?: PipelineStageRunResp;
    };
  }

  const props = defineProps<Props>();

  const stage = computed(() => props.data.stage);
  const status = computed(() => props.data.status);
  const isClickable = computed(() => Boolean(props.data.stageRun));

  const statusText = computed(() => (status.value ? status.value : ''));
  const textColor = computed(() => statusColor(status.value));
  const isRunning = computed(() => status.value === 'running');
</script>
