<template>
  <DetailInfoCard
    :title="t('application.detail.sections.basicInfo')"
    :editable="editable"
    :disabled="disabled"
    @edit="emit('edit')"
  >
    <dl class="app-detail-info-grid">
      <div>
        <dt class="whitespace-nowrap">{{ t('common.name') }}</dt>
        <dd>{{ application.name }}</dd>
      </div>
      <div>
        <dt class="whitespace-nowrap">{{ t('application.code') }}</dt>
        <dd>{{ application.code }}</dd>
      </div>
      <div>
        <dt class="whitespace-nowrap">{{ t('application.kind') }}</dt>
        <dd>
          <AppBadge variant="pill" :tone="applicationKindTone(application.kind)">
            {{ application.kind }}
          </AppBadge>
        </dd>
      </div>
      <div>
        <dt class="whitespace-nowrap">{{ t('common.createdAt') }}</dt>
        <dd class="text-muted-foreground">{{ formatTime(application.created_at) }}</dd>
      </div>
      <div>
        <dt class="whitespace-nowrap">{{ t('common.updatedAt') }}</dt>
        <dd class="text-muted-foreground">{{ formatTime(application.updated_at) }}</dd>
      </div>
    </dl>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
  import { applicationKindTone } from '@/utils/status';
  import { formatTime } from '@/utils/time';

  defineProps<{
    application: ApplicationResp;
    editable: boolean;
    disabled: boolean;
  }>();

  const emit = defineEmits<{
    edit: [];
  }>();

  const { t } = useI18n();
</script>
