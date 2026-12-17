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
      <TabsRoot v-model="activeRoleId">
        <TabsList class="flex gap-1 border-b border-border">
          <TabsTrigger
            v-for="role in user.role_items"
            :key="role.id"
            :value="role.id"
            class="app-tab"
          >
            {{ role.name }}
          </TabsTrigger>
        </TabsList>
        <TabsContent v-for="role in user.role_items" :key="role.id" :value="role.id" class="pt-4">
          <div v-if="role.permission_codes.length > 0" class="flex flex-wrap gap-2">
            <AppBadge v-for="permission in role.permission_codes" :key="permission">
              {{ permission }}
            </AppBadge>
          </div>
          <p v-else class="text-sm text-muted-foreground">{{ t('common.noData') }}</p>
        </TabsContent>
      </TabsRoot>
    </div>
    <div v-else-if="!loading" class="px-5 py-4">
      <p class="text-sm text-muted-foreground">{{ t('common.noData') }}</p>
    </div>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui';
  import { ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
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
