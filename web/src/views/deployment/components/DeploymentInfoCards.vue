<template>
  <DetailInfoCard class="shrink-0" :title="t('deployment.detail.sections.overview')">
    <dl class="app-detail-info-grid">
      <div>
        <dt>{{ t('deployment.fields.deploymentId') }}</dt>
        <dd class="break-all">{{ deploymentId }}</dd>
      </div>
      <div>
        <dt>{{ t('deployment.fields.service') }}</dt>
        <dd v-if="deployment.service_id">
          <router-link
            :to="
              activeProjectId
                ? projectPath(activeProjectId, `/service/${deployment.service_id}`)
                : '/projects'
            "
            class="app-link"
          >
            {{ serviceLabel }}
          </router-link>
        </dd>
        <dd v-else class="text-muted-foreground">-</dd>
      </div>
      <div>
        <dt>{{ t('common.status') }}</dt>
        <dd>
          <AppBadge variant="status" :tone="deploymentStatusTone">
            {{ deployment.status }}
          </AppBadge>
        </dd>
      </div>
      <div v-if="deployment.started_at">
        <dt>{{ t('deployment.fields.startTime') }}</dt>
        <dd class="text-muted-foreground">{{ formatTime(deployment.started_at) }}</dd>
      </div>
      <div v-if="deployment.finished_at">
        <dt>{{ t('deployment.fields.finishTime') }}</dt>
        <dd class="text-muted-foreground">{{ formatTime(deployment.finished_at) }}</dd>
      </div>
      <div v-if="deployment.started_at && deployment.finished_at">
        <dt>{{ t('deployment.fields.duration') }}</dt>
        <dd class="text-muted-foreground">
          {{ formatDuration(deployment.started_at, deployment.finished_at) }}
        </dd>
      </div>
      <div v-if="deployment.error_message" class="sm:col-span-2">
        <dt>{{ t('deployment.fields.errorMessage') }}</dt>
        <dd class="text-destructive">
          <pre class="app-code-content whitespace-pre-wrap break-words">{{
            deployment.error_message
          }}</pre>
        </dd>
      </div>
    </dl>
  </DetailInfoCard>

  <DetailInfoCard class="shrink-0" :title="t('deployment.detail.sections.executionConfig')">
    <dl class="app-detail-info-grid">
      <div>
        <dt>{{ t('deployment.fields.operationType') }}</dt>
        <dd>
          <AppBadge variant="pill">{{ deployment.operation_type }}</AppBadge>
        </dd>
      </div>
      <div>
        <dt>{{ t('deployment.fields.triggerType') }}</dt>
        <dd>
          <AppBadge variant="pill">{{ deployment.trigger_type }}</AppBadge>
        </dd>
      </div>
      <div class="sm:col-span-2">
        <dt>{{ t('deployment.fields.commandText') }}</dt>
        <dd class="break-all">
          {{ deployment.command_text || t('deployment.detail.unrecorded') }}
        </dd>
      </div>
      <div v-if="deploymentPullPolicy">
        <dt>{{ t('deployment.fields.pullPolicy') }}</dt>
        <dd>{{ deploymentPullPolicy }}</dd>
      </div>
    </dl>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type { DeploymentResp } from '@/gen/proto/orbit/v1/deployment/deployment';
  import { projectPath } from '@/router/projectScope';
  import type { statusTone } from '@/utils/status';
  import { formatDuration, formatTime } from '@/utils/time';

  defineProps<{
    deployment: DeploymentResp;
    deploymentId: string;
    activeProjectId: string | null;
    serviceLabel: string;
    deploymentStatusTone: ReturnType<typeof statusTone>;
    deploymentPullPolicy?: string;
  }>();

  const { t } = useI18n();
</script>
