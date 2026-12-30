<template>
  <DetailInfoCard
    :title="t('pipeline.sections.basic')"
    editable
    :disabled="operating"
    @edit="emit('edit')"
  >
    <dl class="app-detail-info-grid">
      <div>
        <dt>{{ t('common.name') }}</dt>
        <dd>{{ pipeline.name }}</dd>
      </div>
      <div>
        <dt>{{ t('common.type') }}</dt>
        <dd>
          <AppBadge :tone="isTemplate ? 'info' : 'success'" variant="category">
            {{ isTemplate ? t('pipeline.kind.template') : t('pipeline.kind.application') }}
          </AppBadge>
        </dd>
      </div>
      <template v-if="!isTemplate">
        <div>
          <dt>{{ t('pipeline.fields.repository') }}</dt>
          <dd>
            <router-link
              :to="
                projectId
                  ? projectPath(projectId, `/repository/${pipeline.repository_id}`)
                  : '/projects'
              "
              class="app-link"
            >
              {{ pipeline.repository_name }}
            </router-link>
          </dd>
        </div>
        <div>
          <dt>{{ t('pipeline.fields.application') }}</dt>
          <dd>
            <router-link
              v-if="hasApplicationBinding && projectId"
              :to="projectPath(projectId, `/application/${pipeline.application_id}`)"
              class="app-link"
            >
              {{ pipeline.application_name }}
            </router-link>
            <span v-else class="text-muted-foreground">{{ t('pipeline.fields.unbound') }}</span>
          </dd>
        </div>
      </template>
      <div>
        <dt>{{ t('pipeline.fields.configVersion') }}</dt>
        <dd>v{{ pipeline.version }}</dd>
      </div>
      <div class="sm:col-span-2">
        <dt>{{ t('pipeline.fields.description') }}</dt>
        <dd>{{ pipeline.description || t('pipeline.fields.emptyDescription') }}</dd>
      </div>
      <div>
        <dt>{{ t('common.createdAt') }}</dt>
        <dd class="text-muted-foreground">{{ formatTime(pipeline.created_at) }}</dd>
      </div>
      <div>
        <dt>{{ t('common.updatedAt') }}</dt>
        <dd class="text-muted-foreground">{{ formatTime(pipeline.updated_at) }}</dd>
      </div>
    </dl>
  </DetailInfoCard>

  <DetailInfoCard v-if="!isTemplate" :title="t('pipeline.sections.sourceAndVersion')">
    <dl class="app-detail-info-grid">
      <div>
        <dt>{{ t('pipeline.fields.sourceTemplate') }}</dt>
        <dd>
          <router-link
            :to="
              projectId
                ? projectPath(projectId, `/pipeline/${pipeline.source_pipeline_id}`)
                : '/projects'
            "
            class="app-link"
          >
            {{ pipeline.source_template_name }} v{{ pipeline.source_template_version }}
          </router-link>
        </dd>
      </div>
      <div v-if="hasApplicationBinding">
        <dt>{{ t('pipeline.fields.sourceVersion') }}</dt>
        <dd>{{ versionStrategyLabel }}</dd>
      </div>
    </dl>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';

  defineProps<{
    pipeline: PipelineResp;
    projectId: string | null;
    isTemplate: boolean;
    hasApplicationBinding: boolean;
    versionStrategyLabel: string;
    operating: boolean;
  }>();

  const emit = defineEmits<{
    edit: [];
  }>();

  const { t } = useI18n();
</script>
