<template>
  <div class="app-inset-panel space-y-2" :class="compact ? 'p-3' : undefined">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="font-medium text-foreground">{{ t('route.certSummary.title') }}</span>
      <div class="flex flex-wrap items-center" :class="compact ? 'gap-1.5' : 'gap-2'">
        <AppBadge v-if="summary.expired" variant="default" tone="error">
          {{ t('route.certSummary.expired') }}
        </AppBadge>
        <AppBadge v-if="!summary.matches_domain" variant="default" tone="warning">
          {{ t('route.certSummary.domainMismatch') }}
        </AppBadge>
      </div>
    </div>

    <dl v-if="compact" class="grid gap-1 text-sm sm:grid-cols-[auto_minmax(0,1fr)] sm:gap-x-4">
      <dt class="text-muted-foreground">{{ t('route.certSummary.dnsNames') }}</dt>
      <dd class="break-all text-foreground">{{ dnsNamesText }}</dd>
      <dt class="text-muted-foreground">{{ t('route.certSummary.notAfter') }}</dt>
      <dd class="tabular-nums text-foreground">{{ formatTime(summary.not_after) }}</dd>
      <template v-if="showIssuer && summary.issuer">
        <dt class="text-muted-foreground">{{ t('route.certSummary.issuer') }}</dt>
        <dd class="break-words text-muted-foreground">{{ summary.issuer }}</dd>
      </template>
    </dl>

    <dl v-else class="app-detail-info-grid">
      <div>
        <dt>{{ t('route.certSummary.dnsNames') }}</dt>
        <dd class="break-all">{{ dnsNamesText }}</dd>
      </div>
      <div>
        <dt>{{ t('route.certSummary.notAfter') }}</dt>
        <dd class="tabular-nums">{{ formatTime(summary.not_after) }}</dd>
      </div>
      <div v-if="showIssuer && summary.issuer">
        <dt>{{ t('route.certSummary.issuer') }}</dt>
        <dd class="break-words text-muted-foreground">{{ summary.issuer }}</dd>
      </div>
    </dl>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import type { RouteCertificateSummaryResp } from '@/gen/proto/orbit/v1/route/route';
  import { formatTime } from '@/utils/time';

  const props = withDefaults(
    defineProps<{
      summary: RouteCertificateSummaryResp;
      compact?: boolean;
      showIssuer?: boolean;
    }>(),
    {
      compact: false,
      showIssuer: false,
    }
  );

  const { t } = useI18n();
  const dnsNamesText = computed(() => props.summary.dns_names.join(', ') || '-');
</script>
