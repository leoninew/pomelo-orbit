<template>
  <DetailInfoCard
    :title="t('userManagement.rolesAndPermissions')"
    :loading="loading"
    :editable="Boolean(user && editable && !error)"
    :disabled="disabled"
    @edit="emit('edit')"
  >
    <div v-if="error" class="px-5 py-4">
      <p class="text-sm text-destructive" role="alert">{{ error }}</p>
    </div>
    <div v-else-if="user && user.role_items.length > 0" class="px-5 py-4">
      <AppTabs v-model="activeRoleId" :items="roleTabs" content-class="pt-4">
        <template v-for="role in user.role_items" :key="role.id" #[role.id]>
          <div v-if="role.permission_codes.length > 0" class="flex flex-wrap gap-2">
            <AppBadge v-for="permission in role.permission_codes" :key="permission">
              {{ permission }}
            </AppBadge>
          </div>
          <p v-else class="text-sm text-muted-foreground">{{ t('common.noData') }}</p>
        </template>
      </AppTabs>
    </div>
    <div v-else-if="!loading" class="px-5 py-4">
      <p class="text-sm text-muted-foreground">{{ t('common.noData') }}</p>
    </div>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppTabs from '@/components/ui/AppTabs.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type { UserResp } from '@/gen/proto/orbit/v1/user/user';

  const props = defineProps<{
    user?: UserResp;
    loading?: boolean;
    error?: string;
    editable: boolean;
    disabled: boolean;
  }>();

  const emit = defineEmits<{ edit: [] }>();
  const { t } = useI18n();
  const activeRoleId = ref('');
  const roleTabs = computed(() =>
    (props.user?.role_items ?? []).map((role) => ({ value: role.id, label: role.name }))
  );

  watch(
    () => props.user?.role_items,
    (roles) => {
      if (!roles || roles.length === 0) {
        activeRoleId.value = '';
        return;
      }
      if (!roles.some((role) => role.id === activeRoleId.value)) {
        activeRoleId.value = roles[0]?.id ?? '';
      }
    },
    { immediate: true }
  );
</script>
