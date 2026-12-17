<template>
  <DetailInfoCard
    :title="t('roleManagement.permissions')"
    :loading="loading"
    :editable="Boolean(!loading && !error && role && editable)"
    :disabled="disabled"
    @edit="emit('edit')"
  >
    <AppLoadingState v-if="loading" size="compact" />
    <p v-else-if="error" class="px-5 py-4 text-sm text-destructive" role="alert">
      {{ error }}
    </p>
    <div v-else class="px-5 py-4">
      <div v-if="role && role.permission_codes.length > 0" class="flex flex-wrap gap-2">
        <AppBadge v-for="code in role.permission_codes" :key="code">
          {{ permissionName(code) }}
        </AppBadge>
      </div>
      <p v-else class="text-sm text-muted-foreground">{{ t('common.noData') }}</p>
    </div>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type { RoleResp } from '@/gen/proto/orbit/v1/role/role';

  withDefaults(
    defineProps<{
      role?: RoleResp;
      loading?: boolean;
      error?: string;
      editable: boolean;
      disabled: boolean;
      permissionName: (code: string) => string;
    }>(),
    { loading: false, error: '' }
  );

  const emit = defineEmits<{ edit: [] }>();
  const { t } = useI18n();
</script>
