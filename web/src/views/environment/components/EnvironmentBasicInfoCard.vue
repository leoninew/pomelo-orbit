<template>
  <DetailInfoCard
    :title="t('project.environment.sections.basicInfo')"
    editable
    :disabled="operating"
    @edit="emit('edit')"
  >
    <dl class="app-detail-info-grid">
      <div>
        <dt>{{ t('project.environment.platform') }}</dt>
        <dd>
          {{ t(`project.environment.platforms.${environment.platform}`) }}
        </dd>
      </div>
      <div>
        <dt>{{ t('project.environment.currentNode') }}</dt>
        <dd class="break-all">
          {{ environment.current_node_id || t('common.notSet') }}
        </dd>
      </div>
      <div>
        <dt>{{ t('project.environment.activeAccess') }}</dt>
        <dd class="break-all">
          <span v-if="activeAccess" class="text-foreground">{{ activeAccess.name }}</span>
          <span v-else class="text-muted-foreground">{{ t('common.notSet') }}</span>
        </dd>
      </div>
      <div>
        <dt>{{ t('project.environment.gateway') }}</dt>
        <dd>
          <router-link
            v-if="environment.gateway_application_id && projectId"
            :to="projectPath(projectId, '/gateway')"
            class="app-link"
          >
            {{ t('project.environment.openGateway') }}
          </router-link>
          <span v-else class="text-muted-foreground">{{ t('common.notSet') }}</span>
        </dd>
      </div>
      <div class="sm:col-span-2">
        <dt>{{ t('project.environment.workspaceRoot') }}</dt>
        <dd class="break-all">
          {{ environment.workspace_root || t('common.notSet') }}
        </dd>
      </div>
    </dl>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type {
    EnvironmentAccessResp,
    EnvironmentResp,
  } from '@/gen/proto/orbit/v1/environment/environment';
  import { projectPath } from '@/router/projectScope';

  defineProps<{
    environment: EnvironmentResp;
    activeAccess?: EnvironmentAccessResp;
    projectId: string | null;
    operating: boolean;
  }>();

  const emit = defineEmits<{
    edit: [];
  }>();

  const { t } = useI18n();
</script>
