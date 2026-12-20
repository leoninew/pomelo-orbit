<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader
        :items="breadcrumbs"
        :title="detail?.version_component?.name || t('service.componentDetail.title')"
      />
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="app-button-primary"
          :disabled="operating || !detail"
          @click="save"
        >
          <Save class="size-4" aria-hidden="true" />
          {{ t('common.save') }}
        </button>
        <button type="button" class="app-button" @click="goBack">
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loading" size="section" />

    <template v-else-if="detail && draft">
      <ServiceComponentRuntimeCard
        :rows="runtimeRows"
        :editing-key="editingRuntimeKey"
        :editing-value="editingRuntimeValue"
        :operating="operating"
        :field-error="runtimeIdentityError"
        @update:editing-value="editingRuntimeValue = $event"
        @edit="startRuntimeEdit"
        @cancel="cancelRuntimeEdit"
        @reset="resetRuntime"
      />

      <ServiceComponentEndpointsCard
        :rows="endpointRows"
        :operating="operating"
        @edit="openEndpointDialog"
        @reset="resetEndpointToVersion"
      />

      <EnvironmentVariableListEditor
        :title="t('environment.title')"
        :rows="environmentEditorRows"
        :saved-rows="savedEnvironmentEditorRows"
        :disabled="operating"
        :allow-add="false"
        :allow-remove="false"
        :default-values="environmentDefaultValues"
        :default-value-label="t('service.componentDetail.defaultValue')"
        :value-label="t('service.componentDetail.currentValue')"
        :deleted-row-ids="deletedEnvironmentRowIds"
        :resettable-row-ids="resettableEnvironmentRowIds"
        :reset-label="t('service.componentDetail.reset')"
        :dirty="environmentDirty"
        @update:rows="updateEnvironmentRows"
        @reset:row="resetEnvironmentRow"
        @save="persistComponentEnvironment"
      />

      <ServiceComponentMountsCard
        :rows="mountRows"
        :operating="operating"
        @edit="openMountDialog"
        @reset="resetMountToVersion"
      />

      <ServiceComponentResourcesCard
        :fields="resourceFields"
        :deleted="resourceDeleted"
        :editing-key="editingResourceKey"
        :editing-value="editingResourceValue"
        :operating="operating"
        @update:editing-value="editingResourceValue = $event"
        @edit="startResourceEdit"
        @cancel="cancelResourceEdit"
        @reset="resetResourceToVersion"
        @reset-all="resetResourcesToVersion"
      />
    </template>

    <ServiceComponentMountDialog
      :open="mountDialogOpen"
      :mount="editingMount"
      :busy="operating"
      @update:open="mountDialogOpen = $event"
      @confirm="saveMountDialog"
    />

    <ServiceComponentEndpointDialog
      :open="endpointDialogOpen"
      :endpoint="editingEndpointRow"
      :busy="operating"
      @update:open="setEndpointDialogOpen"
      @confirm="saveEndpointDialog"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Save } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { serviceApi } from '@/api/service/service';
  import EnvironmentVariableListEditor from '@/components/environment/EnvironmentVariableListEditor.vue';
  import type { EnvironmentVariableListRow } from '@/components/environment/environmentVariableList';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useToast } from '@/composables/useToast';
  import type {
    ServiceComponentDetailResp,
    ServiceResp,
  } from '@/gen/proto/orbit/v1/service/service';
  import { projectPath } from '@/router/projectScope';
  import { useProjectStore } from '@/stores/project';
  import { parseGroupAdd, validComponentUser } from '@/utils/componentIdentity';
  import ServiceComponentEndpointDialog from './components/ServiceComponentEndpointDialog.vue';
  import ServiceComponentEndpointsCard from './components/ServiceComponentEndpointsCard.vue';
  import ServiceComponentMountsCard from './components/ServiceComponentMountsCard.vue';
  import ServiceComponentResourcesCard from './components/ServiceComponentResourcesCard.vue';
  import ServiceComponentRuntimeCard, {
    type RuntimeRowItem,
  } from './components/ServiceComponentRuntimeCard.vue';
  import {
    componentEnvironmentListRows,
    componentEnvironmentRowsEqual,
    resetComponentEnvironmentRow,
    updateComponentEnvironmentRows,
    type ServiceComponentEnvironmentRow,
  } from './serviceComponentEnvironment';
  import { resetComponentMount, type ServiceComponentMountRow } from './serviceComponentMount';
  import ServiceComponentMountDialog from './ServiceComponentMountDialog.vue';
  import {
    buildServiceComponentEnvironmentPayload,
    buildServiceComponentOverlayDraft,
    buildServiceComponentOverlayPayload,
    emptyRuntimeOverlayDraft,
    PULL_POLICY_VALUES,
    RESTART_POLICY_VALUES,
    type EndpointRow,
    type EndpointValues,
    type ResourceField,
    type RuntimeFieldKey,
    type RuntimeOverlayDraft,
  } from './serviceComponentOverlay';

  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();

  const loading = ref(false);
  const operating = ref(false);
  let active = true;
  let loadRequestSeq = 0;

  const serviceId = computed(() => String(route.params.id || ''));
  const componentId = computed(() => String(route.params.componentId || ''));

  const service = ref<ServiceResp>();
  const detail = ref<ServiceComponentDetailResp>();
  const breadcrumbs = computed(() => {
    const currentService = service.value;
    const projectId = projectStore.activeProjectId;
    if (!currentService || !detail.value || !projectId) {
      return [];
    }
    return [
      {
        label: currentService.application_name,
        to: projectPath(projectId, `/service/${currentService.id}`),
      },
    ];
  });

  const environmentRows = ref<ServiceComponentEnvironmentRow[]>([]);
  const savedEnvironmentRows = ref<ServiceComponentEnvironmentRow[]>([]);
  const environmentEditorRows = computed(() => componentEnvironmentListRows(environmentRows.value));
  const savedEnvironmentEditorRows = computed(() =>
    componentEnvironmentListRows(savedEnvironmentRows.value)
  );
  const environmentDefaultValues = computed(() =>
    Object.fromEntries(environmentRows.value.map((row) => [row.key, row.base]))
  );
  const deletedEnvironmentRowIds = computed(() =>
    environmentRows.value.filter((row) => row.deleted).map((row) => row.key)
  );
  const resettableEnvironmentRowIds = computed(() =>
    environmentRows.value.filter((row) => row.deleted || row.overridden).map((row) => row.key)
  );
  const environmentDirty = computed(
    () => !componentEnvironmentRowsEqual(environmentRows.value, savedEnvironmentRows.value)
  );

  const mountRows = ref<ServiceComponentMountRow[]>([]);
  const mountDialogOpen = ref(false);
  const editingMountTarget = ref<string | null>(null);

  const endpointRows = ref<EndpointRow[]>([]);
  const endpointDialogOpen = ref(false);
  const editingEndpointIdentity = ref<string | null>(null);

  const runtimeDraft = reactive<RuntimeOverlayDraft>(emptyRuntimeOverlayDraft());
  const editingRuntimeKey = ref<RuntimeFieldKey | null>(null);
  const editingRuntimeValue = ref('');

  const resourceDeleted = ref(false);
  const resourceFields = ref<ResourceField[]>([]);
  const editingResourceKey = ref<ResourceField['key'] | null>(null);
  const editingResourceValue = ref('');

  function isCurrentTarget(
    targetProjectId: string,
    targetServiceId: string,
    targetComponentId: string
  ): boolean {
    return (
      active &&
      projectStore.activeProjectId === targetProjectId &&
      serviceId.value === targetServiceId &&
      componentId.value === targetComponentId
    );
  }

  function applyDraft(value: ServiceComponentDetailResp) {
    const next = buildServiceComponentOverlayDraft(value);
    for (const key of Object.keys(runtimeDraft) as RuntimeFieldKey[]) {
      Object.assign(runtimeDraft[key], next.runtimeDraft[key]);
    }
    environmentRows.value = next.environmentRows;
    savedEnvironmentRows.value = next.environmentRows.map((row) => ({ ...row }));
    mountRows.value = next.mountRows;
    endpointRows.value = next.endpointRows;
    resourceDeleted.value = next.resourceDeleted;
    resourceFields.value = next.resourceFields;
  }

  function resetEditingState() {
    cancelRuntimeEdit();
    cancelResourceEdit();
    closeMountDialog();
    closeEndpointDialog();
  }

  function updateEnvironmentRows(rows: EnvironmentVariableListRow[]) {
    environmentRows.value = updateComponentEnvironmentRows(environmentRows.value, rows);
  }

  function resetEnvironmentRow(editorRow: EnvironmentVariableListRow) {
    environmentRows.value = resetComponentEnvironmentRow(environmentRows.value, editorRow.id);
  }

  async function persistComponentEnvironment() {
    const component = detail.value?.service_component;
    const currentProjectId = projectStore.activeProjectId;
    if (!component || operating.value) {
      return;
    }
    if (!currentProjectId) {
      toast.error(t('common.selectProject'));
      return;
    }
    const currentServiceId = serviceId.value;
    const currentComponentId = componentId.value;
    operating.value = true;
    try {
      const updated = await serviceApi.updateComponent(
        currentProjectId,
        currentServiceId,
        currentComponentId,
        buildServiceComponentEnvironmentPayload(component, environmentRows.value)
      );
      if (!isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)) {
        return;
      }
      if (detail.value) {
        detail.value = { ...detail.value, service_component: updated };
        savedEnvironmentRows.value = environmentRows.value.map((row) => ({ ...row }));
      }
      toast.success(t('environment.saved'));
    } catch (error) {
      if (!isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('environment.saveFailed'));
    } finally {
      if (active) {
        operating.value = false;
      }
    }
  }

  function commitResourceEdit() {
    const key = editingResourceKey.value;
    if (!key) {
      return;
    }
    const field = resourceFields.value.find((item) => item.key === key);
    if (field) {
      field.value = editingResourceValue.value;
    }
    cancelResourceEdit();
  }

  function startResourceEdit(field: ResourceField) {
    if (editingResourceKey.value && editingResourceKey.value !== field.key) {
      commitResourceEdit();
    }
    editingResourceKey.value = field.key;
    editingResourceValue.value = field.value;
  }

  function cancelResourceEdit() {
    editingResourceKey.value = null;
    editingResourceValue.value = '';
  }

  function resetResourceToVersion(field: ResourceField) {
    field.value = field.base;
    cancelResourceEdit();
  }

  function resetResourcesToVersion() {
    resourceDeleted.value = false;
    resourceFields.value.forEach((field) => {
      field.value = field.base;
    });
    cancelResourceEdit();
  }

  const editingMount = computed(() =>
    mountRows.value.find((row) => row.target === editingMountTarget.value)
  );

  function openMountDialog(row: ServiceComponentMountRow) {
    editingMountTarget.value = row.target;
    mountDialogOpen.value = true;
  }

  function closeMountDialog() {
    mountDialogOpen.value = false;
    editingMountTarget.value = null;
  }

  function saveMountDialog(row: ServiceComponentMountRow) {
    const index = mountRows.value.findIndex((item) => item.target === row.target);
    if (index >= 0) {
      mountRows.value[index] = row;
    }
    closeMountDialog();
  }

  function resetMountToVersion(row: ServiceComponentMountRow) {
    resetComponentMount(row);
    closeMountDialog();
  }

  const editingEndpointRow = computed(() =>
    endpointRows.value.find((row) => row.identity === editingEndpointIdentity.value)
  );

  function openEndpointDialog(row: EndpointRow) {
    editingEndpointIdentity.value = row.identity;
    endpointDialogOpen.value = true;
  }

  function closeEndpointDialog() {
    endpointDialogOpen.value = false;
    editingEndpointIdentity.value = null;
  }

  function setEndpointDialogOpen(open: boolean) {
    if (open) {
      endpointDialogOpen.value = true;
      return;
    }
    closeEndpointDialog();
  }

  function saveEndpointDialog(values: EndpointValues) {
    const row = editingEndpointRow.value;
    if (!row) {
      return;
    }
    row.value = { ...values };
    row.deleted = false;
    closeEndpointDialog();
  }

  function resetEndpointToVersion(row: EndpointRow) {
    row.value = { ...row.base };
    row.deleted = false;
    closeEndpointDialog();
  }

  const runtimeRows = computed<RuntimeRowItem[]>(() => [
    {
      key: 'user',
      label: t('application.componentDetail.fields.user'),
      kind: 'input',
      values: [],
      state: runtimeDraft.user,
    },
    {
      key: 'group_add',
      label: t('application.componentDetail.fields.groupAdd'),
      kind: 'input',
      values: [],
      state: runtimeDraft.group_add,
    },
    {
      key: 'pull_policy',
      label: t('application.componentDetail.fields.pullPolicy'),
      kind: 'select',
      values: PULL_POLICY_VALUES,
      state: runtimeDraft.pull_policy,
    },
    {
      key: 'restart_policy',
      label: t('application.componentDetail.fields.restartPolicy'),
      kind: 'select',
      values: RESTART_POLICY_VALUES,
      state: runtimeDraft.restart_policy,
    },
    {
      key: 'entrypoint',
      label: t('application.componentDetail.fields.containerEntrypoint'),
      kind: 'textarea',
      values: [],
      state: runtimeDraft.entrypoint,
    },
    {
      key: 'command',
      label: t('application.componentDetail.fields.command'),
      kind: 'textarea',
      values: [],
      state: runtimeDraft.command,
    },
  ]);

  function runtimeIdentityError(field: RuntimeRowItem): string {
    const value =
      editingRuntimeKey.value === field.key
        ? editingRuntimeValue.value
        : field.state.overridden
          ? field.state.value
          : '';
    if (field.key === 'user' && !validComponentUser(value)) {
      return t('application.componentDetail.validation.user');
    }
    if (field.key === 'group_add' && parseGroupAdd(value) === null) {
      return t('application.componentDetail.validation.groupAdd');
    }
    return '';
  }

  function commitRuntimeEdit() {
    const key = editingRuntimeKey.value;
    if (!key) {
      return;
    }
    const state = runtimeDraft[key];
    state.value = editingRuntimeValue.value;
    state.overridden = true;
    cancelRuntimeEdit();
  }

  function startRuntimeEdit(field: RuntimeRowItem) {
    if (editingRuntimeKey.value && editingRuntimeKey.value !== field.key) {
      commitRuntimeEdit();
    }
    editingRuntimeKey.value = field.key;
    editingRuntimeValue.value = field.state.overridden ? field.state.value : field.state.base;
  }

  function cancelRuntimeEdit() {
    editingRuntimeKey.value = null;
    editingRuntimeValue.value = '';
  }

  function resetRuntime(field: RuntimeRowItem) {
    const state = runtimeDraft[field.key];
    state.value = '';
    state.overridden = false;
    cancelRuntimeEdit();
  }

  const draft = computed(() => Boolean(detail.value?.version_component));

  async function load() {
    const requestSeq = ++loadRequestSeq;
    const currentServiceId = serviceId.value;
    const currentComponentId = componentId.value;
    const currentProjectId = projectStore.activeProjectId;
    if (!currentServiceId || !currentComponentId) {
      service.value = undefined;
      detail.value = undefined;
      loading.value = false;
      return;
    }
    if (!currentProjectId) {
      service.value = undefined;
      detail.value = undefined;
      loading.value = false;
      toast.error(t('common.selectProject'));
      await router.push('/projects');
      return;
    }
    loading.value = true;
    try {
      const [serviceValue, value] = await Promise.all([
        serviceApi.get(currentProjectId, currentServiceId),
        serviceApi.getComponent(currentProjectId, currentServiceId, currentComponentId),
      ]);
      if (
        requestSeq !== loadRequestSeq ||
        !isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)
      ) {
        return;
      }
      service.value = serviceValue;
      detail.value = value;
      applyDraft(value);
    } catch (error) {
      if (
        requestSeq !== loadRequestSeq ||
        !isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)
      ) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('service.componentDetail.loadFailed'));
      await router.push(projectPath(currentProjectId, `/service/${currentServiceId}`));
    } finally {
      if (active && requestSeq === loadRequestSeq) {
        loading.value = false;
      }
    }
  }

  function goBack() {
    const projectId = projectStore.activeProjectId;
    void router.push(
      projectId ? projectPath(projectId, `/service/${serviceId.value}`) : '/projects'
    );
  }

  async function save() {
    if (operating.value || !detail.value) {
      return;
    }
    commitRuntimeEdit();
    commitResourceEdit();
    const invalidRuntime = runtimeRows.value.find((field) => Boolean(runtimeIdentityError(field)));
    if (invalidRuntime) {
      editingRuntimeKey.value = invalidRuntime.key;
      editingRuntimeValue.value = invalidRuntime.state.overridden
        ? invalidRuntime.state.value
        : invalidRuntime.state.base;
      return;
    }
    const currentProjectId = projectStore.activeProjectId;
    if (!currentProjectId) {
      toast.error(t('common.selectProject'));
      return;
    }
    const currentServiceId = serviceId.value;
    const currentComponentId = componentId.value;
    operating.value = true;
    try {
      const updated = await serviceApi.updateComponent(
        currentProjectId,
        currentServiceId,
        currentComponentId,
        buildServiceComponentOverlayPayload({
          runtimeDraft,
          environmentRows: environmentRows.value,
          mountRows: mountRows.value,
          endpointRows: endpointRows.value,
          resourceDeleted: resourceDeleted.value,
          resourceFields: resourceFields.value,
        })
      );
      if (!isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)) {
        return;
      }
      if (detail.value) {
        const nextDetail: ServiceComponentDetailResp = {
          ...detail.value,
          service_component: updated,
        };
        detail.value = nextDetail;
        applyDraft(nextDetail);
      }
      toast.success(t('service.componentDetail.savedPendingDeploy'));
    } catch (error) {
      if (!isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('service.componentDetail.saveFailed'));
    } finally {
      if (active) {
        operating.value = false;
      }
    }
  }

  watch(
    () => [serviceId.value, componentId.value, projectStore.activeProjectId] as const,
    () => {
      resetEditingState();
      void load();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
  });
</script>
