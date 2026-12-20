<template>
  <AppDialog
    :open="isOpen"
    :title="t('service.stop.dialogTitle')"
    width-class="w-[min(420px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form novalidate @submit.prevent="handleStopOk">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="space-y-4">
        <p class="text-sm text-muted-foreground">{{ t('service.stop.confirm') }}</p>
        <label class="flex items-center gap-2">
          <input v-model="removeVolumes" type="checkbox" class="app-checkbox" />
          <span class="text-sm text-foreground">{{ t('service.stop.removeVolumes') }}</span>
        </label>
      </div>
      <p v-if="submitError" class="app-field-error mt-3" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.stop')"
        variant="destructive"
        @cancel="close"
        @confirm="handleStopOk"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { applicationApi } from '@/api/application/application';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import { useToast } from '@/composables/useToast';
  import { projectPath } from '@/router/projectScope';
  import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';

  const props = withDefaults(
    defineProps<{
      projectId: string | null;
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:busy': [busy: boolean];
    stopped: [];
  }>();

  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();

  const isOpen = ref(false);
  const operating = ref(false);
  const targetService = ref<ServiceResp | null>(null);
  const removeVolumes = ref(false);
  const submitError = ref('');

  const isBusy = computed(() => operating.value || props.busy);

  function setOperating(value: boolean) {
    operating.value = value;
    emit('update:busy', value);
  }

  function resetState() {
    isOpen.value = false;
    targetService.value = null;
    removeVolumes.value = false;
    submitError.value = '';
  }

  function open(service: ServiceResp) {
    if (isBusy.value) {
      return;
    }
    targetService.value = service;
    removeVolumes.value = false;
    submitError.value = '';
    isOpen.value = true;
  }

  function close() {
    if (operating.value) {
      return;
    }
    resetState();
  }

  function handleOpenChange(openValue: boolean) {
    if (!openValue) {
      close();
    }
  }

  async function handleStopOk() {
    const service = targetService.value;
    const projectId = props.projectId;
    if (!service || !projectId || isBusy.value) {
      return;
    }
    submitError.value = '';
    setOperating(true);
    try {
      const result = await applicationApi.stop(projectId, service.application_id, {
        service_id: service.id,
        remove_volumes: removeVolumes.value,
      });
      toast.success(t('service.toast.stopQueued'));
      resetState();
      if (result.deployment_id) {
        await router.push(projectPath(projectId, `/deployment/${result.deployment_id}`));
        return;
      }
      emit('stopped');
    } catch (error) {
      submitError.value = error instanceof Error ? error.message : t('service.toast.stopFailed');
    } finally {
      setOperating(false);
    }
  }

  watch(
    () => props.projectId,
    () => {
      resetState();
    }
  );

  defineExpose({
    open,
    close,
  });
</script>
