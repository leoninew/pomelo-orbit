<template>
  <AppDialog
    :open="isOpen"
    :title="t('service.copy.title')"
    :description="t('service.copy.description')"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="copyService">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="space-y-1.5">
        <label class="app-field-label mb-1.5 block">
          {{ t('service.copy.targetProject') }}
          <span class="text-destructive">*</span>
        </label>
        <ComboboxSelect
          :model-value="targetProjectId"
          :options="projectOptions"
          :placeholder="t('service.copy.selectProject')"
          :empty-text="t('service.copy.noProjects')"
          :invalid="Boolean(projectError)"
          :disabled="isBusy"
          width-class="w-full"
          @update:model-value="handleProjectChange"
        />
        <p v-if="projectError" class="app-field-error" role="alert">
          {{ projectError }}
        </p>
        <p v-if="!projectOptions.length" class="text-sm text-muted-foreground">
          {{ t('service.copy.noProjects') }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="service-copy-versions" class="app-field-label mb-1.5 block">
          {{ t('service.copy.versions') }}
        </label>
        <SelectControl
          id="service-copy-versions"
          v-model="versionScope"
          :options="versionScopeOptions"
          :disabled="isBusy"
          reset-value="latest"
        />
      </div>
      <fieldset v-if="directoryState.ready" :disabled="isBusy">
        <DeploymentDirectoryField
          v-model="directoryState.directory"
          :platform="directoryState.platform"
          :runtime-directory="directoryState.runtimeDirectory"
          :error="directoryState.error"
          @update:model-value="directoryState.error = ''"
        />
      </fieldset>
      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.copy')"
        :confirm-disabled="!directoryState.ready"
        @cancel="close"
        @confirm="copyService"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { serviceApi } from '@/api/service/service';
  import DeploymentDirectoryField from '@/components/deployment/DeploymentDirectoryField.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import ComboboxSelect, { type ComboboxOptionValue } from '@/components/ui/ComboboxSelect.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useDeploymentDirectory } from '@/composables/useDeploymentDirectory';
  import { useToast } from '@/composables/useToast';
  import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';

  const props = withDefaults(
    defineProps<{
      service: ServiceResp | undefined;
      projectId: string | null;
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:busy': [busy: boolean];
  }>();

  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const isOpen = ref(false);
  const operating = ref(false);
  const loadingDirectory = ref(false);
  const targetProjectId = ref('');
  const versionScope = ref('latest');
  const projectError = ref('');
  const submitError = ref('');

  const copyDeploymentDirectory = useDeploymentDirectory(() => targetProjectId.value);
  const directoryState = copyDeploymentDirectory.state;

  let openRequestSeq = 0;
  let directoryRequestSeq = 0;

  const isBusy = computed(() => operating.value || loadingDirectory.value || props.busy);
  const projectOptions = computed(() =>
    projectStore.activeProjects
      .filter((project) => project.id !== props.projectId)
      .map((project) => ({ value: project.id, label: project.name, description: project.code }))
  );
  const versionScopeOptions = computed(() => [
    { value: 'latest', label: t('service.copy.latestVersion') },
    { value: 'all', label: t('service.copy.allVersions') },
  ]);

  function setOperating(value: boolean) {
    operating.value = value;
    emit('update:busy', value);
  }

  function resetState() {
    isOpen.value = false;
    targetProjectId.value = '';
    versionScope.value = 'latest';
    projectError.value = '';
    submitError.value = '';
    loadingDirectory.value = false;
  }

  function close() {
    if (operating.value) {
      return;
    }
    openRequestSeq += 1;
    directoryRequestSeq += 1;
    resetState();
  }

  function handleOpenChange(openValue: boolean) {
    if (!openValue) {
      close();
    }
  }

  function handleProjectChange(value: ComboboxOptionValue) {
    targetProjectId.value = String(value);
    projectError.value = '';
  }

  async function open() {
    const projectId = props.projectId;
    if (!props.service || !projectId || isBusy.value) {
      return;
    }
    const requestSeq = ++openRequestSeq;
    try {
      if (!projectStore.projects.length) {
        setOperating(true);
        try {
          await projectStore.fetchProjects();
        } finally {
          setOperating(false);
        }
      }
      if (requestSeq !== openRequestSeq || props.projectId !== projectId) {
        return;
      }
      targetProjectId.value = '';
      versionScope.value = 'latest';
      projectError.value = '';
      submitError.value = '';
      isOpen.value = true;
    } catch (error) {
      if (requestSeq !== openRequestSeq || props.projectId !== projectId) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('service.copy.loadProjectsFailed'));
    }
  }

  watch(targetProjectId, async (nextTargetProjectId) => {
    const requestSeq = ++directoryRequestSeq;
    submitError.value = '';
    const current = props.service;
    if (!nextTargetProjectId || !current) {
      loadingDirectory.value = false;
      return;
    }
    loadingDirectory.value = true;
    try {
      await copyDeploymentDirectory.load(
        nextTargetProjectId,
        {
          deployment_directory: '',
          directory_target_revision: 0,
          runtime_directory: '',
          runtime_target_revision: 0,
        },
        current.code
      );
    } catch (error) {
      if (requestSeq !== directoryRequestSeq || targetProjectId.value !== nextTargetProjectId) {
        return;
      }
      submitError.value =
        error instanceof Error ? error.message : t('service.copy.loadDirectoryFailed');
    } finally {
      if (requestSeq === directoryRequestSeq) {
        loadingDirectory.value = false;
      }
    }
  });

  async function copyService() {
    const current = props.service;
    const sourceProjectId = props.projectId;
    if (!current || !sourceProjectId || isBusy.value) {
      return;
    }
    submitError.value = '';
    projectError.value = targetProjectId.value ? '' : t('service.copy.projectRequired');
    if (projectError.value) {
      return;
    }
    if (!copyDeploymentDirectory.validate(t('service.deploy.directoryInvalid'))) {
      return;
    }
    const nextTargetProjectId = targetProjectId.value;
    const targetProjectName = projectStore.projects.find(
      (project) => project.id === nextTargetProjectId
    )?.name;
    setOperating(true);
    try {
      const copied = await serviceApi.copy(sourceProjectId, current.id, {
        target_project_id: nextTargetProjectId,
        copy_all_versions: versionScope.value === 'all',
        ...copyDeploymentDirectory.payload(),
      });
      resetState();
      projectStore.setActiveProject(nextTargetProjectId);
      await router.push(projectPath(nextTargetProjectId, `/service/${copied.id}`));
      toast.success(t('service.copy.success', { project: targetProjectName, code: current.code }));
    } catch (error) {
      submitError.value = error instanceof Error ? error.message : t('service.copy.failed');
    } finally {
      setOperating(false);
    }
  }

  watch(
    () => [props.projectId, props.service?.id] as const,
    () => {
      openRequestSeq += 1;
      directoryRequestSeq += 1;
      resetState();
    }
  );

  onUnmounted(() => {
    openRequestSeq += 1;
    directoryRequestSeq += 1;
  });

  defineExpose({
    open,
    close,
  });
</script>
