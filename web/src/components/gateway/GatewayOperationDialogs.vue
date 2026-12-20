<template>
  <AppDialog
    v-model:open="isDeployDialogOpen"
    :title="t('gateway.deploy.dialogTitle')"
    :busy="isBusy"
    width-class="w-[min(480px,calc(100vw-32px))]"
  >
    <form novalidate @submit.prevent="handleDeployOk">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="space-y-4">
        <p class="text-sm text-muted-foreground">{{ t('gateway.deploy.description') }}</p>
        <DeploymentDirectoryField
          v-model="directoryState.directory"
          :platform="directoryState.platform"
          :runtime-directory="directoryState.runtimeDirectory"
          :error="directoryState.error"
          :gateway="true"
          @update:model-value="directoryState.error = ''"
        />
        <DeploymentPullPolicyField v-model="deployForm.pull_policy" />
        <label class="flex items-center gap-2">
          <input v-model="deployForm.force_recreate" type="checkbox" class="app-checkbox" />
          <span class="text-sm text-foreground">{{ t('gateway.deploy.forceRecreate') }}</span>
        </label>
      </div>
      <p v-if="deploySubmitError" class="app-field-error mt-3" role="alert">
        {{ deploySubmitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-disabled="!directoryState.ready"
        @cancel="isDeployDialogOpen = false"
        @confirm="handleDeployOk"
      />
    </template>
  </AppDialog>

  <AppDialog
    v-model:open="isStopDialogOpen"
    :title="t('gateway.stop.dialogTitle')"
    :busy="isBusy"
    width-class="w-[min(420px,calc(100vw-32px))]"
  >
    <form novalidate @submit.prevent="handleStopOk">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="space-y-4">
        <p class="text-sm text-muted-foreground">{{ t('gateway.stop.confirm') }}</p>
        <label class="flex items-center gap-2">
          <input v-model="stopForm.remove_volumes" type="checkbox" class="app-checkbox" />
          <span class="text-sm text-foreground">{{ t('gateway.stop.removeVolumes') }}</span>
        </label>
      </div>
      <p v-if="stopSubmitError" class="app-field-error mt-3" role="alert">
        {{ stopSubmitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        variant="destructive"
        @cancel="isStopDialogOpen = false"
        @confirm="handleStopOk"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { applicationApi } from '@/api/application/application';
  import { serviceApi } from '@/api/service/service';
  import DeploymentDirectoryField from '@/components/deployment/DeploymentDirectoryField.vue';
  import DeploymentPullPolicyField from '@/components/deployment/DeploymentPullPolicyField.vue';
  import type { RuntimeContainerLogTarget } from '@/components/service/runtimeContainerLogs';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import { useDeploymentDirectory } from '@/composables/useDeploymentDirectory';
  import { useToast } from '@/composables/useToast';
  import { projectPath } from '@/router/projectScope';
  import { MANAGED_GATEWAY_COMPONENT_NAME } from '@/constants/gateway';
  import type { GatewayResp } from '@/gen/proto/orbit/v1/gateway/gateway';
  import { ensureProjectExecutionReady } from '@/router/projectReadiness';

  const props = withDefaults(
    defineProps<{
      gateway: GatewayResp | null;
      projectId: string | null;
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:busy': [busy: boolean];
    deployed: [target: RuntimeContainerLogTarget];
    stopped: [];
  }>();

  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();

  const deploymentDirectory = useDeploymentDirectory(() => props.projectId);
  const directoryState = deploymentDirectory.state;

  const operating = ref(false);
  const isBusy = computed(() => operating.value || props.busy);

  const isDeployDialogOpen = ref(false);
  const deploySubmitError = ref('');
  const deployForm = reactive({
    force_recreate: false,
    pull_policy: 'missing',
  });

  const isStopDialogOpen = ref(false);
  const stopSubmitError = ref('');
  const stopForm = reactive({
    remove_volumes: false,
  });

  watch(
    () => props.projectId,
    () => {
      isDeployDialogOpen.value = false;
      isStopDialogOpen.value = false;
      deploySubmitError.value = '';
      stopSubmitError.value = '';
    }
  );

  function setOperating(value: boolean) {
    operating.value = value;
    emit('update:busy', value);
  }

  async function openDeploy() {
    const current = props.gateway;
    if (!current || isBusy.value) {
      return;
    }
    deploySubmitError.value = '';
    deployForm.force_recreate = false;
    deployForm.pull_policy = 'missing';
    if (!current.service_id) {
      toast.error(t('gateway.toast.noService'));
      return;
    }
    if (!props.projectId) {
      toast.error(t('gateway.toast.loadDetailFailed'));
      return;
    }
    try {
      if (!(await deploymentDirectory.load(props.projectId, current, current.service_code))) {
        return;
      }
      isDeployDialogOpen.value = true;
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('service.toast.loadFailed'));
    }
  }

  async function handleDeployOk() {
    const current = props.gateway;
    deploySubmitError.value = '';
    if (!current || isBusy.value) {
      return;
    }
    if (!current.service_id) {
      deploySubmitError.value = t('gateway.toast.deployServiceRequired');
      return;
    }
    if (!deploymentDirectory.validate(t('service.deploy.directoryInvalid'))) {
      return;
    }
    if (!props.projectId) {
      deploySubmitError.value = t('gateway.toast.loadDetailFailed');
      return;
    }
    setOperating(true);
    try {
      const projectId = props.projectId;
      if (!(await ensureProjectExecutionReady(projectId, router, 'cd'))) {
        return;
      }
      const result = await serviceApi.deploy(projectId, current.service_id, {
        ...deploymentDirectory.payload(),
        force_recreate: deployForm.force_recreate,
        pull_policy: deployForm.pull_policy,
      });
      for (const warning of result.warnings) {
        toast.error(warning);
      }
      toast.success(t('gateway.toast.deployQueued'));
      isDeployDialogOpen.value = false;
      emit('deployed', {
        applicationId: current.id,
        serviceId: current.service_id,
        component: MANAGED_GATEWAY_COMPONENT_NAME,
        deploymentId: result.deployment_id,
        title: t('gateway.actions.logs'),
      });
    } catch (err: unknown) {
      deploySubmitError.value =
        err instanceof Error ? err.message : t('gateway.toast.deployFailed');
    } finally {
      setOperating(false);
    }
  }

  function openStop() {
    const current = props.gateway;
    if (!current?.service_id || isBusy.value) {
      return;
    }
    stopSubmitError.value = '';
    stopForm.remove_volumes = false;
    isStopDialogOpen.value = true;
  }

  async function handleStopOk() {
    const current = props.gateway;
    stopSubmitError.value = '';
    if (!current || isBusy.value) {
      return;
    }
    if (!current.service_id) {
      stopSubmitError.value = t('gateway.toast.serviceRequired');
      return;
    }
    if (!props.projectId) {
      stopSubmitError.value = t('gateway.toast.loadDetailFailed');
      return;
    }
    setOperating(true);
    try {
      const result = await applicationApi.stop(props.projectId, current.id, {
        service_id: current.service_id,
        remove_volumes: stopForm.remove_volumes,
      });
      toast.success(t('gateway.toast.stopQueued'));
      isStopDialogOpen.value = false;
      if (result.deployment_id) {
        await router.push(projectPath(props.projectId, `/deployment/${result.deployment_id}`));
        return;
      }
      emit('stopped');
    } catch (err: unknown) {
      stopSubmitError.value = err instanceof Error ? err.message : t('gateway.toast.stopFailed');
    } finally {
      setOperating(false);
    }
  }

  defineExpose({
    openDeploy,
    openStop,
  });
</script>
