<template>
  <template v-if="pipelineRunExists">
    <AppTruncatedText v-if="truncate" :text="pipelineRunId" as-child>
      <router-link :to="projectPath(projectId, `/pipeline-run/${pipelineRunId}`)" class="app-link">
        {{ pipelineRunId }}
      </router-link>
    </AppTruncatedText>
    <router-link
      v-else
      :to="projectPath(projectId, `/pipeline-run/${pipelineRunId}`)"
      class="app-link break-all"
    >
      {{ pipelineRunId }}
    </router-link>
  </template>
  <div v-else-if="truncate" class="flex min-w-0 items-center gap-1.5">
    <AppTruncatedText :text="pipelineRunId" class="min-w-0 text-muted-foreground" />
    <AppBadge class="shrink-0">{{ t('artifact.deleted') }}</AppBadge>
  </div>
  <span v-else class="inline-flex flex-wrap items-center gap-1.5">
    <span class="break-all text-sm text-muted-foreground">
      {{ pipelineRunId }}
    </span>
    <AppBadge>{{ t('artifact.deleted') }}</AppBadge>
  </span>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import { projectPath } from '@/router/projectScope';

  const { t } = useI18n();

  withDefaults(
    defineProps<{
      projectId: string;
      pipelineRunId: string;
      pipelineRunExists: boolean;
      truncate?: boolean;
    }>(),
    { truncate: false }
  );
</script>
