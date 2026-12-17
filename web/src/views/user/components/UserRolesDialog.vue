<template>
  <AppDialog
    :open="open"
    :title="t('userManagement.roles')"
    width-class="w-[min(600px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <AppLoadingState v-if="loadingRoles" size="section" />
    <div v-else-if="rolesError" class="space-y-3 py-6 text-center">
      <p class="text-sm text-destructive" role="alert">{{ rolesError }}</p>
      <button type="button" class="app-button" :disabled="busy" @click="fetchRoles">
        {{ t('common.retry') }}
      </button>
    </div>
    <form v-else class="space-y-4" novalidate @submit.prevent="handleSubmit">
      <div class="grid gap-2 sm:grid-cols-2">
        <label v-for="role in roleOptions" :key="role.id" class="app-detail-list-item">
          <input
            v-model="selectedRoleIds"
            type="checkbox"
            :value="role.id"
            class="app-checkbox mt-0.5"
            :disabled="busy"
          />
          <span>
            <span class="block text-foreground">{{ role.name }}</span>
            <span class="block text-sm text-muted-foreground">{{ role.code }}</span>
          </span>
        </label>
      </div>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>

    <p v-if="submitError" class="app-field-error mt-3" role="alert">
      {{ submitError }}
    </p>

    <template #footer>
      <AppDialogActions
        :busy="busy"
        :confirm-disabled="loadingRoles || Boolean(rolesError)"
        @cancel="handleOpenChange(false)"
        @confirm="handleSubmit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { roleApi } from '@/api/role/role';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import type { RoleResp } from '@/gen/proto/orbit/v1/role/role';

  const props = defineProps<{
    open: boolean;
    initialRoleIds: string[];
    busy?: boolean;
    submitError?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [roleIds: string[]];
  }>();

  const { t } = useI18n();
  const roleOptions = ref<RoleResp[]>([]);
  const rolesLoaded = ref(false);
  const loadingRoles = ref(false);
  const rolesError = ref('');
  const selectedRoleIds = ref<string[]>([]);

  let active = true;
  let loadSeq = 0;

  onUnmounted(() => {
    active = false;
    loadSeq += 1;
  });

  async function fetchRoles() {
    const seq = ++loadSeq;
    loadingRoles.value = true;
    rolesError.value = '';
    try {
      const res = await roleApi.list({ page: 1, per_page: 100 });
      if (!active || seq !== loadSeq) {
        return;
      }
      roleOptions.value = res.items;
      rolesLoaded.value = true;
    } catch (error: unknown) {
      if (!active || seq !== loadSeq) {
        return;
      }
      rolesError.value =
        error instanceof Error ? error.message : t('userManagement.loadRolesFailed');
    } finally {
      if (active && seq === loadSeq) {
        loadingRoles.value = false;
      }
    }
  }

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && props.busy) {
      return;
    }
    emit('update:open', nextOpen);
  }

  function handleSubmit() {
    if (props.busy || loadingRoles.value || Boolean(rolesError.value)) {
      return;
    }
    emit('submit', [...selectedRoleIds.value]);
  }

  watch(
    () => props.open,
    (open) => {
      if (open) {
        selectedRoleIds.value = [...props.initialRoleIds];
        if (!rolesLoaded.value && !loadingRoles.value) {
          void fetchRoles();
        }
      } else {
        loadSeq += 1;
        loadingRoles.value = false;
      }
    },
    { immediate: true }
  );
</script>
