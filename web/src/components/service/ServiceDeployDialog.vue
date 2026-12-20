<template>
  <AppDialog
    :open="isOpen"
    :title="t('service.deploy.dialogTitle')"
    @update:open="handleOpenChange"
  >
    <form novalidate @submit.prevent="handleDeployOk">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="space-y-4">
        <div class="space-y-1.5">
          <label class="app-field-label mb-1.5 block">
            {{ t('service.deploy.selectVersion') }}
            <span class="text-destructive">*</span>
          </label>
          <ComboboxSelect
            :model-value="form.version_id"
            :options="versionSelectOptions"
            :placeholder="t('service.deploy.selectVersion')"
            :invalid="Boolean(versionError)"
            width-class="w-full"
            @update:model-value="handleVersionChange"
          />
          <p v-if="versionError" class="app-field-error" role="alert">
            {{ versionError }}
          </p>
        </div>
        <DeploymentDirectoryField
          v-model="directoryState.directory"
          :platform="directoryState.platform"
          :runtime-directory="directoryState.runtimeDirectory"
          :error="directoryState.error"
          @update:model-value="directoryState.error = ''"
        />
        <DeploymentPullPolicyField v-model="form.pull_policy" />
        <label class="flex items-center gap-2">
          <input v-model="form.force_recreate" type="checkbox" class="app-checkbox" />
          <span class="text-sm text-foreground">{{ t('service.deploy.forceRecreate') }}</span>
        </label>
        <label
          v-if="targetService?.application_kind === 'standard'"
          class="flex items-center gap-2"
        >
          <input v-model="form.join_traefik_network" type="checkbox" class="app-checkbox" />
          <span class="text-sm text-foreground">{{ t('service.deploy.joinTraefikNetwork') }}</span>
        </label>
      </div>
      <p v-if="submitError" class="app-field-error mt-3" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.deploy')"
        :confirm-disabled="!directoryState.ready"
        @cancel="close"
        @confirm="handleDeployOk"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { applicationApi } from '@/api/application/application';
  import { serviceApi } from '@/api/service/service';
  import DeploymentDirectoryField from '@/components/deployment/DeploymentDirectoryField.vue';
  import DeploymentPullPolicyField from '@/components/deployment/DeploymentPullPolicyField.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import ComboboxSelect, { type ComboboxOptionValue } from '@/components/ui/ComboboxSelect.vue';
  import { useDeploymentDirectory } from '@/composables/useDeploymentDirectory';
  import { useToast } from '@/composables/useToast';
  import type { VersionResp } from '@/gen/proto/orbit/v1/application/version';
  import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';
  import { ensureProjectExecutionReady } from '@/router/projectReadiness';
  import { projectPath } from '@/router/projectScope';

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
    deployed: [];
  }>();

  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();

  const deploymentDirectory = useDeploymentDirectory(() => props.projectId);
  const directoryState = deploymentDirectory.state;

  const isOpen = ref(false);
  const operating = ref(false);
  const targetService = ref<ServiceResp | null>(null);
  const versions = ref<VersionResp[]>([]);
  const versionError = ref('');
  const submitError = ref('');
  const form = reactive({
    version_id: '',
    force_recreate: false,
    pull_policy: 'missing',
    join_traefik_network: true,
  });

  let openRequestSeq = 0;

  const isBusy = computed(() => operating.value || props.busy);
  const versionSelectOptions = computed(() =>
    versions.value.map((version) => ({
      value: version.id,
      label: version.label,
      description: version.status,
    }))
  );

  function setOperating(value: boolean) {
    operating.value = value;
    emit('update:busy', value);
  }

  function resetState() {
    isOpen.value = false;
    targetService.value = null;
    versions.value = [];
    versionError.value = '';
    submitError.value = '';
    Object.assign(form, {
      version_id: '',
      force_recreate: false,
      pull_policy: 'missing',
      join_traefik_network: true,
    });
  }

  function close() {
    if (operating.value) {
      return;
    }
    openRequestSeq += 1;
    resetState();
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      close();
    }
  }

  function handleVersionChange(value: ComboboxOptionValue) {
    form.version_id = String(value || '');
    versionError.value = '';
  }

  async function open(service: ServiceResp) {
    const projectId = props.projectId;
    if (!projectId || service.application_kind === 'gateway' || isBusy.value) {
      return;
    }
    const requestSeq = ++openRequestSeq;
    targetService.value = service;
    try {
      const page = await applicationApi.listVersions(projectId, service.application_id, {
        per_page: 100,
      });
      if (requestSeq !== openRequestSeq || props.projectId !== projectId) {
        return;
      }
      if (!(await deploymentDirectory.load(projectId, service, service.code))) {
        return;
      }
      if (requestSeq !== openRequestSeq || props.projectId !== projectId) {
        return;
      }
      versions.value = page.items;
      Object.assign(form, {
        version_id: service.version_id,
        force_recreate: false,
        pull_policy: 'missing',
        join_traefik_network: true,
      });
      versionError.value = '';
      submitError.value = '';
      isOpen.value = true;
    } catch (error) {
      if (requestSeq !== openRequestSeq || props.projectId !== projectId) {
        return;
      }
      targetService.value = null;
      toast.error(error instanceof Error ? error.message : t('service.toast.loadFailed'));
    }
  }

  async function handleDeployOk() {
    const service = targetService.value;
    const projectId = props.projectId;
    if (!service || !projectId || service.application_kind === 'gateway' || isBusy.value) {
      return;
    }
    submitError.value = '';
    versionError.value = form.version_id ? '' : t('service.deploy.versionRequired');
    if (!deploymentDirectory.validate(t('service.deploy.directoryInvalid')) || versionError.value) {
      return;
    }
    setOperating(true);
    try {
      if (!(await ensureProjectExecutionReady(projectId, router, 'cd'))) {
        return;
      }
      const result = await serviceApi.deploy(projectId, service.id, {
        version_id: form.version_id,
        ...deploymentDirectory.payload(),
        force_recreate: form.force_recreate,
        pull_policy: form.pull_policy,
        join_traefik_network: form.join_traefik_network,
      });
      for (const warning of result.warnings) {
        toast.error(warning);
      }
      toast.success(t('service.toast.deployQueued'));
      resetState();
      if (result.deployment_id) {
        await router.push(projectPath(projectId, `/deployment/${result.deployment_id}`));
        return;
      }
      emit('deployed');
    } catch (error) {
      submitError.value = error instanceof Error ? error.message : t('service.toast.deployFailed');
    } finally {
      setOperating(false);
    }
  }

  watch(
    () => props.projectId,
    () => {
      openRequestSeq += 1;
      resetState();
    }
  );

  onUnmounted(() => {
    openRequestSeq += 1;
  });

  defineExpose({
    open,
    close,
  });
</script>
