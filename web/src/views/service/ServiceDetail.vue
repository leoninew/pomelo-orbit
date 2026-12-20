<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader
        :items="[]"
        :title="service?.application_name || t('service.detail.title')"
      />
      <div class="flex flex-wrap items-center gap-2">
        <button v-if="service" class="app-button" :disabled="operating" @click="openCopyDialog">
          <Copy class="size-4" />
          {{ t('common.copy') }}
        </button>
        <button v-if="service" class="app-button" :disabled="operating" @click="openPreviewDrawer">
          <FileCode2 class="size-4" />
          {{ t('application.detail.actions.preview') }}
        </button>
        <AppTooltip
          v-if="service"
          :content="
            service.application_kind === 'gateway' ? t('service.deploy.gatewayEntry') : undefined
          "
        >
          <span :tabindex="service.application_kind === 'gateway' ? 0 : undefined">
            <button
              v-if="service"
              class="app-button-primary"
              :disabled="operating || service.application_kind === 'gateway'"
              @click="openDeployDialog"
            >
              <Rocket class="size-4" />
              {{ t('service.actions.deploy') }}
            </button>
          </span>
        </AppTooltip>
        <button
          v-if="service"
          class="app-button-danger"
          :disabled="operating || !canStopService"
          @click="openStopDialog"
        >
          <Square class="size-4" />
          {{ t('service.actions.stop') }}
        </button>
        <button
          v-if="service"
          class="app-button-danger"
          :disabled="operating || !canDeleteService"
          @click="openDeleteDialog"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button class="app-button" @click="goToServices">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loading && !service" size="section" />
    <AppEmptyState v-else-if="!service" :message="t('service.detail.notFound')" />

    <template v-else>
      <DetailInfoCard
        :title="t('service.detail.sections.basic')"
        editable
        :disabled="operating"
        @edit="openBasicEditDialog"
      >
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('service.fields.application') }}</dt>
            <dd>
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(
                        projectStore.activeProjectId,
                        `/application/${service.application_id}`
                      )
                    : '/projects'
                "
                class="app-link"
              >
                {{ service.application_name }}
              </router-link>
            </dd>
          </div>
          <div>
            <dt>{{ t('service.fields.code') }}</dt>
            <dd>{{ service.code }}</dd>
          </div>
          <div>
            <dt>{{ t('service.fields.version') }}</dt>
            <dd>
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(projectStore.activeProjectId, `/version/${service.version_id}`)
                    : '/projects'
                "
                class="app-link"
              >
                {{ service.version_label }}
              </router-link>
            </dd>
          </div>
          <div>
            <dt>{{ t('common.status') }}</dt>
            <dd>
              <ServiceStatusBadge :status="service.status" />
            </dd>
          </div>
          <div class="sm:col-span-2">
            <dt>{{ t('service.fields.runtimeDirectory') }}</dt>
            <dd class="break-all">
              {{ service.runtime_directory || '-' }}
            </dd>
          </div>
          <div>
            <dt>{{ t('common.updatedAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(service.updated_at) }}</dd>
          </div>
          <div>
            <dt>{{ t('common.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(service.created_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>
      <ServiceComponentsCard
        :project-id="projectStore.activeProjectId ?? ''"
        :service="service"
        :loading="loading"
        @view-logs="openLogsDrawer"
      />
      <EnvironmentVariableListEditor
        :title="t('environment.title')"
        :rows="environmentRows"
        :saved-rows="savedEnvironmentRows"
        :disabled="operating"
        :validate-key="validateEnvironmentKey"
        @update:rows="environmentRows = $event"
        @save="persistEnvironment"
      />
    </template>

    <ServiceCopyDialog
      ref="copyDialog"
      :service="service"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="copyBusy = $event"
    />

    <ServiceBasicEditDialog
      ref="basicEditDialog"
      :service="service"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="basicEditBusy = $event"
      @saved="setService"
    />

    <ServiceDeployDialog
      ref="deployDialog"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="deployBusy = $event"
      @deployed="load"
    />

    <ServiceStopDialog
      ref="stopDialog"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="stopBusy = $event"
      @stopped="load"
    />

    <AppDialog
      v-model:open="isDeleteDialogOpen"
      :title="t('service.detail.dialog.confirmDelete')"
      :busy="operating"
      width-class="w-[min(420px,calc(100vw-32px))]"
    >
      <p class="text-sm text-muted-foreground">
        {{ t('service.detail.dialog.deleteConfirm', { code: service?.code || '-' }) }}
      </p>
      <p v-if="deleteError" class="app-field-error mt-3" role="alert">
        {{ deleteError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="closeDeleteDialog"
          @confirm="deleteService"
        />
      </template>
    </AppDialog>

    <ServiceComposePreviewDrawer
      ref="previewDrawer"
      :service="service"
      :project-id="projectStore.activeProjectId"
    />

    <RuntimeContainerLogsDrawer
      v-if="runtimeLogTarget"
      v-model:open="logsDrawerOpen"
      :target="runtimeLogTarget"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Copy, FileCode2, Rocket, Square, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { serviceApi } from '@/api/service/service';
  import EnvironmentVariableListEditor from '@/components/environment/EnvironmentVariableListEditor.vue';
  import {
    cloneEnvironmentVariableRows,
    environmentVariableRowsFromEntries,
    type EnvironmentVariableEntry,
    type EnvironmentVariableListRow,
  } from '@/components/environment/environmentVariableList';
  import RuntimeContainerLogsDrawer from '@/components/service/RuntimeContainerLogsDrawer.vue';
  import type { RuntimeContainerLogTarget } from '@/components/service/runtimeContainerLogs';
  import ServiceDeployDialog from '@/components/service/ServiceDeployDialog.vue';
  import ServiceStatusBadge from '@/components/service/ServiceStatusBadge.vue';
  import ServiceStopDialog from '@/components/service/ServiceStopDialog.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { provideLogStreamCache } from '@/composables/useLogStream';
  import { useToast } from '@/composables/useToast';
  import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';
  import ServiceBasicEditDialog from './components/ServiceBasicEditDialog.vue';
  import ServiceComponentsCard from './components/ServiceComponentsCard.vue';
  import ServiceComposePreviewDrawer from './components/ServiceComposePreviewDrawer.vue';
  import ServiceCopyDialog from './components/ServiceCopyDialog.vue';

  const environmentKeyPattern = /^[A-Za-z_][A-Za-z0-9_]*$/;

  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();
  provideLogStreamCache(() => `${projectStore.activeProjectId}:${String(route.params.id ?? '')}`);

  const loading = ref(false);
  let loadRequestSeq = 0;

  const service = ref<ServiceResp>();
  const serviceId = computed(() => String(route.params.id || ''));

  const copyDialog = ref<InstanceType<typeof ServiceCopyDialog>>();
  const basicEditDialog = ref<InstanceType<typeof ServiceBasicEditDialog>>();
  const deployDialog = ref<InstanceType<typeof ServiceDeployDialog>>();
  const stopDialog = ref<InstanceType<typeof ServiceStopDialog>>();
  const previewDrawer = ref<InstanceType<typeof ServiceComposePreviewDrawer>>();

  const copyBusy = ref(false);
  const basicEditBusy = ref(false);
  const deployBusy = ref(false);
  const stopBusy = ref(false);
  const localOperating = ref(false);
  const operating = computed(
    () =>
      copyBusy.value ||
      basicEditBusy.value ||
      deployBusy.value ||
      stopBusy.value ||
      localOperating.value
  );

  const isDeleteDialogOpen = ref(false);
  const deleteError = ref('');

  const environmentRows = ref<EnvironmentVariableListRow[]>([]);
  const savedEnvironmentRows = ref<EnvironmentVariableListRow[]>([]);
  const logsDrawerOpen = ref(false);
  const runtimeLogTarget = ref<RuntimeContainerLogTarget>();

  const canStopService = computed(() => Boolean(service.value));
  const canDeleteService = computed(
    () => service.value?.status === 'stopped' || service.value?.status === 'faulted'
  );

  function selectedProjectId() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      throw new Error(t('application.toast.selectProjectRequired'));
    }
    return projectId;
  }

  function setEnvironmentRows(value: ServiceResp) {
    const rows = environmentVariableRowsFromEntries(value.env, 'service-environment');
    environmentRows.value = rows;
    savedEnvironmentRows.value = cloneEnvironmentVariableRows(rows);
  }

  function setService(value: ServiceResp) {
    service.value = value;
    setEnvironmentRows(value);
    if (value.effective_error) {
      toast.error(
        t('service.detail.effectiveConfigUnavailable', { error: value.effective_error }),
        8000
      );
    }
  }

  function closeOverlays() {
    copyDialog.value?.close();
    basicEditDialog.value?.close();
    deployDialog.value?.close();
    stopDialog.value?.close();
    previewDrawer.value?.close();
    closeDeleteDialog();
    logsDrawerOpen.value = false;
    runtimeLogTarget.value = undefined;
  }

  async function load() {
    const requestSeq = ++loadRequestSeq;
    const currentServiceId = serviceId.value;
    const currentProjectId = projectStore.activeProjectId;
    if (!currentServiceId) {
      service.value = undefined;
      loading.value = false;
      return;
    }
    if (!currentProjectId) {
      service.value = undefined;
      loading.value = false;
      toast.error(t('application.toast.selectProjectRequired'));
      await router.push('/projects');
      return;
    }
    loading.value = true;
    try {
      const value = await serviceApi.get(currentProjectId, currentServiceId);
      if (
        requestSeq !== loadRequestSeq ||
        serviceId.value !== currentServiceId ||
        projectStore.activeProjectId !== currentProjectId
      ) {
        return;
      }
      setService(value);
    } catch (error) {
      if (
        requestSeq !== loadRequestSeq ||
        serviceId.value !== currentServiceId ||
        projectStore.activeProjectId !== currentProjectId
      ) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('service.toast.loadDetailFailed'));
      await router.push(projectPath(currentProjectId, '/services'));
    } finally {
      if (requestSeq === loadRequestSeq) {
        loading.value = false;
      }
    }
  }

  function validateEnvironmentKey(key: string) {
    return environmentKeyPattern.test(key) ? undefined : t('environment.validation.invalidKey');
  }

  function openCopyDialog() {
    void copyDialog.value?.open();
  }

  function openBasicEditDialog() {
    void basicEditDialog.value?.open();
  }

  function openPreviewDrawer() {
    void previewDrawer.value?.open();
  }

  function openDeployDialog() {
    if (!service.value) {
      return;
    }
    void deployDialog.value?.open(service.value);
  }

  function openStopDialog() {
    if (!service.value || !canStopService.value) {
      return;
    }
    stopDialog.value?.open(service.value);
  }

  async function persistEnvironment(entries: EnvironmentVariableEntry[]) {
    if (operating.value) {
      return;
    }
    localOperating.value = true;
    try {
      const updated = await serviceApi.updateEnv(selectedProjectId(), serviceId.value, {
        env: entries,
      });
      setService(updated);
      toast.success(t('environment.saved'));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('environment.saveFailed'));
    } finally {
      localOperating.value = false;
    }
  }

  function openLogsDrawer(component: string) {
    const current = service.value;
    if (!current) {
      return;
    }
    const componentName = component.trim();
    runtimeLogTarget.value = {
      applicationId: current.application_id,
      serviceId: current.id,
      component: componentName,
      title:
        current.application_kind === 'gateway'
          ? t('gateway.actions.logs')
          : t('service.logs.titleWithComponent', { component: componentName }),
    };
    logsDrawerOpen.value = true;
  }

  function openDeleteDialog() {
    if (!canDeleteService.value || operating.value) {
      return;
    }
    deleteError.value = '';
    isDeleteDialogOpen.value = true;
  }

  function closeDeleteDialog() {
    isDeleteDialogOpen.value = false;
    deleteError.value = '';
  }

  function goToServices() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/services') : '/projects');
  }

  async function deleteService() {
    if (operating.value) {
      return;
    }
    localOperating.value = true;
    try {
      const projectId = selectedProjectId();
      await serviceApi.remove(projectId, serviceId.value);
      closeDeleteDialog();
      toast.success(t('service.toast.deleteSuccess'));
      await router.push(projectPath(projectId, '/services'));
    } catch (error) {
      deleteError.value = error instanceof Error ? error.message : t('service.toast.deleteFailed');
    } finally {
      localOperating.value = false;
    }
  }

  watch(
    () => [serviceId.value, projectStore.activeProjectId] as const,
    () => {
      closeOverlays();
      void load();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    loadRequestSeq += 1;
  });
</script>
