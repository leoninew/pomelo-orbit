<template>
  <AppDialog
    :open="open"
    :title="t('roleManagement.editPermissions')"
    width-class="w-[min(600px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <AppLoadingState v-if="loading" size="compact" />
    <div v-else-if="loadError" class="flex flex-col items-center gap-3 py-8 text-center">
      <p class="text-sm text-destructive" role="alert">{{ loadError }}</p>
      <button type="button" class="app-button" :disabled="loading" @click="loadPermissions">
        {{ t('common.retry') }}
      </button>
    </div>
    <AppEmptyState
      v-else-if="permissions.length === 0"
      :message="t('roleManagement.permissionsEmpty')"
      size="compact"
    />
    <form v-else class="space-y-2" novalidate @submit.prevent="handleSubmit">
      <div class="grid gap-2 sm:grid-cols-2">
        <label
          v-for="permission in permissions"
          :key="permission.code"
          class="app-detail-list-item"
        >
          <input
            v-model="selectedCodes"
            type="checkbox"
            class="app-checkbox mt-0.5"
            :value="permission.code"
            :disabled="busy"
          />
          <span>
            <span class="block text-foreground">{{ permission.name }}</span>
            <span class="block text-sm text-muted-foreground">{{ permission.code }}</span>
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
        :confirm-disabled="confirmDisabled"
        :confirm-label="t('common.save')"
        @cancel="handleOpenChange(false)"
        @confirm="handleSubmit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { roleApi } from '@/api/role/role';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import type { PermissionResp } from '@/gen/proto/orbit/v1/role/role';
  import { isAbortError } from '@/utils/api-error';

  const props = defineProps<{
    open: boolean;
    initialCodes: string[];
    busy: boolean;
    submitError?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [codes: string[]];
    loaded: [permissions: PermissionResp[]];
  }>();

  const { t } = useI18n();
  const permissions = ref<PermissionResp[]>([]);
  const selectedCodes = ref<string[]>([]);
  const loading = ref(false);
  const loadError = ref('');

  let active = true;
  let loadSeq = 0;
  let loadAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    loadSeq += 1;
    loadAbort?.abort();
    loadAbort = undefined;
  });

  const confirmDisabled = computed(
    () => loading.value || Boolean(loadError.value) || permissions.value.length === 0
  );

  function resetDialogState() {
    loadSeq += 1;
    loadAbort?.abort();
    loadAbort = undefined;
    loading.value = false;
    loadError.value = '';
    selectedCodes.value = [];
  }

  async function loadPermissions() {
    if (!props.open) {
      return;
    }
    const seq = ++loadSeq;
    loadAbort?.abort();
    const controller = new AbortController();
    loadAbort = controller;
    loading.value = true;
    loadError.value = '';
    try {
      const resp = await roleApi.listPermissions(controller.signal);
      if (!active || !props.open || seq !== loadSeq) {
        return;
      }
      permissions.value = resp.items;
      emit('loaded', resp.items);
    } catch (error) {
      if (!active || !props.open || seq !== loadSeq || isAbortError(error)) {
        return;
      }
      loadError.value =
        error instanceof Error ? error.message : t('roleManagement.permissionsLoadFailed');
    } finally {
      if (loadAbort === controller) {
        loadAbort = undefined;
      }
      if (active && seq === loadSeq) {
        loading.value = false;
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
    if (props.busy || confirmDisabled.value) {
      return;
    }
    emit('submit', [...selectedCodes.value]);
  }

  watch(
    () => props.open,
    (open) => {
      if (open) {
        selectedCodes.value = [...props.initialCodes];
        void loadPermissions();
      } else {
        resetDialogState();
      }
    },
    { immediate: true }
  );
</script>
