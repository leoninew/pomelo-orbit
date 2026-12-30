<template>
  <DetailInfoCard :title="t('pipelineRun.basicInfo')">
    <dl class="app-detail-info-grid">
      <div>
        <dt>{{ t('pipelineRun.fields.runId') }}</dt>
        <dd class="break-all">{{ run.id }}</dd>
      </div>
      <div>
        <dt>{{ t('pipelineRun.fields.pipeline') }}</dt>
        <dd>
          <router-link
            :to="projectId ? projectPath(projectId, `/pipeline/${run.pipeline_id}`) : '/projects'"
            class="app-link"
          >
            {{ run.pipeline_name }}
          </router-link>
        </dd>
      </div>
      <div>
        <dt>{{ t('pipelineRun.fields.repository') }}</dt>
        <dd>
          <router-link
            :to="
              projectId ? projectPath(projectId, `/repository/${run.repository_id}`) : '/projects'
            "
            class="app-link"
          >
            {{ run.repository_name }}
          </router-link>
        </dd>
      </div>
      <div>
        <dt>{{ t('pipelineRun.fields.triggerBranch') }}</dt>
        <dd>{{ run.repository_ref }}</dd>
      </div>
      <div>
        <dt>{{ t('common.status') }}</dt>
        <dd>
          <AppBadge variant="status" :tone="pipelineStatusTone">
            {{ run.status }}
          </AppBadge>
        </dd>
      </div>
      <div>
        <dt>{{ t('pipelineRun.fields.configVersion') }}</dt>
        <dd>
          <AppBadge>v{{ run.pipeline_version }}</AppBadge>
        </dd>
      </div>
      <div v-if="run.started_at">
        <dt>{{ t('pipelineRun.fields.startTime') }}</dt>
        <dd class="text-muted-foreground">{{ formatTime(run.started_at) }}</dd>
      </div>
      <div>
        <dt>{{ t('common.createdAt') }}</dt>
        <dd class="text-muted-foreground">{{ formatTime(run.created_at) }}</dd>
      </div>
      <div v-if="run.started_at && run.finished_at">
        <dt>{{ t('pipelineRun.fields.duration') }}</dt>
        <dd class="text-muted-foreground">
          {{ formatDuration(run.started_at, run.finished_at) }}
        </dd>
      </div>
      <div v-if="run.error_message" class="sm:col-span-2">
        <dt>{{ t('pipelineRun.fields.errorMessage') }}</dt>
        <dd class="app-code-content whitespace-pre-wrap break-words text-destructive">
          {{ run.error_message }}
        </dd>
      </div>
    </dl>
  </DetailInfoCard>

  <DetailInfoCard :title="t('pipelineRun.executionConfig')">
    <dl class="app-detail-info-grid">
      <div>
        <dt>{{ t('pipelineRun.fields.triggerType') }}</dt>
        <dd>
          <AppBadge variant="pill">{{ run.trigger }}</AppBadge>
        </dd>
      </div>
      <div v-if="run.environment_id">
        <dt>{{ t('pipelineRun.fields.executionEnvironment') }}</dt>
        <dd>
          <router-link
            :to="projectId ? projectPath(projectId, '/environment') : '/projects'"
            class="app-link"
          >
            {{ t('nav.environment') }}
          </router-link>
          <span v-if="run.environment_target_type" class="text-muted-foreground">
            · {{ t(`project.environment.targetTypes.${run.environment_target_type}`) }}
          </span>
        </dd>
      </div>
      <div>
        <dt>{{ t('pipelineRun.fields.snapshot') }}</dt>
        <dd>
          <router-link
            :to="
              projectId
                ? projectPath(projectId, `/pipeline/snapshot/${run.snapshot_id}`)
                : '/projects'
            "
            class="app-link break-all"
          >
            {{ run.snapshot_id }}
          </router-link>
        </dd>
      </div>
      <div v-if="run.retry_of">
        <dt>{{ t('pipelineRun.fields.retryOf') }}</dt>
        <dd>
          <router-link
            :to="projectId ? projectPath(projectId, `/pipeline-run/${run.retry_of}`) : '/projects'"
            class="app-link break-all"
          >
            {{ run.retry_of }}
          </router-link>
        </dd>
      </div>
    </dl>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type { PipelineRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
  import { projectPath } from '@/router/projectScope';
  import { statusTone } from '@/utils/status';
  import { formatDuration, formatTime } from '@/utils/time';

  const props = defineProps<{
    run: PipelineRunResp;
    projectId: string | null;
  }>();

  const { t } = useI18n();
  const pipelineStatusTone = computed(() => statusTone(props.run.status));
</script>
