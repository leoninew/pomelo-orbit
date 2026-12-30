<template>
  <div class="space-y-1.5 border-t border-border pt-4">
    <label for="route-form-https-mode" class="app-field-label block">
      {{ t('route.syncCertificateMode') }}
    </label>
    <SelectControl
      id="route-form-https-mode"
      :model-value="httpsMode"
      :options="httpsOptions"
      :disabled="disabled"
      :invalid="Boolean(httpsModeError)"
      @update:model-value="emit('update:https-mode', $event)"
    />
    <p v-if="httpsModeError" class="app-field-error" role="alert">
      {{ httpsModeError }}
    </p>
    <p v-else-if="acmeHint" class="app-field-hint">
      {{ acmeHint }}
    </p>

    <div v-if="httpsMode === 'manual'" class="space-y-2 pt-1">
      <div class="flex flex-wrap items-center gap-3">
        <button type="button" class="app-button" :disabled="disabled" @click="fileInput?.click()">
          <Upload class="size-4" />
          {{ t('route.selectPemFile') }}
        </button>
        <span class="text-sm text-muted-foreground">
          {{
            pemFileName ||
            t(isEdit && originalHttpsMode === 'manual' ? 'route.savedPemHint' : 'route.pemFileHint')
          }}
        </span>
        <input
          ref="fileInput"
          type="file"
          accept=".pem"
          class="hidden"
          @change="emit('select-file', $event)"
        />
      </div>
      <p v-if="pemContentError" class="app-field-error" role="alert">
        {{ pemContentError }}
      </p>
      <p v-if="showManualDomainChangedWarning" class="app-field-warning" role="alert">
        {{ t('route.hints.manualDomainChanged') }}
      </p>
    </div>

    <div v-if="httpsMode === 'mkcert'" class="space-y-2 pt-1">
      <p v-if="showMkcertDomainChangedHint" class="app-field-hint">
        {{ t('route.hints.mkcertDomainChanged') }}
      </p>
      <label v-else-if="canRegenerateMkcert" class="flex cursor-pointer items-center gap-2">
        <input
          :checked="regenerateCert"
          type="checkbox"
          class="app-checkbox"
          :disabled="disabled"
          @change="emit('update:regenerate-cert', ($event.target as HTMLInputElement).checked)"
        />
        <span class="text-sm text-foreground">{{ t('route.regenerateCert') }}</span>
      </label>
    </div>

    <RouteCertificateSummaryCard
      v-if="showCertSummary && certSummary"
      :summary="certSummary"
      compact
    />
  </div>
</template>

<script setup lang="ts">
  import { Upload } from '@lucide/vue';
  import { ref } from 'vue';
  import { useI18n } from 'vue-i18n';
  import RouteCertificateSummaryCard from '@/components/route/RouteCertificateSummaryCard.vue';
  import type { RouteHttpsMode } from '@/components/route/routeForm';
  import SelectControl, {
    type SelectOption,
    type SelectOptionValue,
  } from '@/components/ui/SelectControl.vue';
  import type { RouteResp } from '@/gen/proto/orbit/v1/route/route';

  defineProps<{
    httpsMode: RouteHttpsMode;
    httpsOptions: SelectOption[];
    httpsModeError: string;
    acmeHint: string;
    pemFileName: string;
    pemContentError: string;
    isEdit: boolean;
    originalHttpsMode: RouteHttpsMode;
    showManualDomainChangedWarning: boolean;
    showMkcertDomainChangedHint: boolean;
    canRegenerateMkcert: boolean;
    regenerateCert: boolean;
    showCertSummary: boolean;
    certSummary?: RouteResp['cert_summary'];
    disabled: boolean;
  }>();

  const emit = defineEmits<{
    'update:https-mode': [value: SelectOptionValue];
    'update:regenerate-cert': [value: boolean];
    'select-file': [event: Event];
  }>();

  const { t } = useI18n();
  const fileInput = ref<HTMLInputElement>();
</script>
