<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader
        :items="breadcrumbs"
        :title="detail?.version_component?.name || '组件配置'"
      />
      <div class="flex flex-wrap items-center gap-2">
        <button class="app-button-primary" :disabled="operating || !detail" @click="save">
          <Save class="size-4" />
          {{ t('common.save') }}
        </button>
        <button class="app-button" @click="goBack">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loading" size="section" />

    <template v-else-if="detail && draft">
      <DetailInfoCard class="order-0" :title="t('service.componentDetail.runtimeTitle')">
        <div class="overflow-x-auto">
          <table class="app-data-table table-fixed min-w-[760px]">
            <colgroup>
              <col class="w-[24%]" />
              <col class="w-[28%]" />
              <col class="w-[33%]" />
              <col class="w-[15%]" />
            </colgroup>
            <thead>
              <tr>
                <th>配置</th>
                <th>{{ t('service.componentDetail.defaultValue') }}</th>
                <th>{{ t('service.componentDetail.currentValue') }}</th>
                <th>{{ t('common.operation') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="field in runtimeRows" :key="field.key">
                <td class="text-foreground">{{ field.label }}</td>
                <td class="max-w-0 text-muted-foreground">
                  <AppTruncatedText
                    :text="displayValue(field.state.base)"
                    :class="{ 'app-code-content': field.kind === 'textarea' }"
                  />
                </td>
                <td class="max-w-0">
                  <SelectControl
                    v-if="editingRuntimeKey === field.key && field.kind === 'select'"
                    v-model="editingRuntimeValue"
                    :options="field.values"
                    :aria-label="field.label"
                  />
                  <AppInput
                    v-else-if="editingRuntimeKey === field.key && field.kind === 'input'"
                    v-model="editingRuntimeValue"
                    :class="runtimeIdentityError(field) ? 'app-input-error' : ''"
                    :aria-label="field.label"
                    :aria-invalid="runtimeIdentityError(field) ? 'true' : undefined"
                    :aria-describedby="
                      runtimeIdentityError(field) ? `identity-${field.key}-error` : undefined
                    "
                  />
                  <AppTextarea
                    v-else-if="editingRuntimeKey === field.key && field.kind === 'textarea'"
                    v-model="editingRuntimeValue"
                    class="app-code-content"
                    :aria-label="field.label"
                    rows="3"
                  />
                  <AppTruncatedText
                    v-else
                    :text="displayValue(field.state.value)"
                    class="h-9 leading-9"
                    :class="[
                      field.kind === 'textarea' ? 'app-code-content' : '',
                      runtimeFieldDiffers(field.state)
                        ? 'text-[var(--orbit-signal-warning-ink)]'
                        : 'text-foreground',
                    ]"
                  />
                  <p
                    v-if="runtimeIdentityError(field)"
                    :id="`identity-${field.key}-error`"
                    class="app-field-error"
                    role="alert"
                  >
                    {{ runtimeIdentityError(field) }}
                  </p>
                </td>
                <td class="app-table-actions whitespace-nowrap">
                  <div v-if="editingRuntimeKey === field.key" class="flex h-9 items-center gap-2">
                    <button class="app-link-muted" :disabled="operating" @click="cancelRuntimeEdit">
                      {{ t('common.cancel') }}
                    </button>
                  </div>
                  <div v-else class="flex h-9 items-center gap-2">
                    <button class="app-link" :disabled="operating" @click="startRuntimeEdit(field)">
                      {{ t('common.edit') }}
                    </button>
                    <button
                      v-if="field.state.overridden"
                      class="app-link-muted"
                      :disabled="operating"
                      @click="resetRuntime(field)"
                    >
                      {{ t('service.componentDetail.reset') }}
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </DetailInfoCard>

      <EnvironmentVariableListEditor
        :title="t('environment.title')"
        class="order-2"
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

      <DetailInfoCard class="order-4" title="资源配额">
        <template #actions>
          <button
            v-if="resourceDeleted"
            class="app-link"
            :disabled="operating"
            @click="resetResourcesToVersion()"
          >
            {{ t('service.componentDetail.reset') }}
          </button>
        </template>
        <AppEmptyState v-if="resourceFields.length === 0" size="compact" />
        <div v-else class="overflow-x-auto">
          <table class="app-data-table table-fixed min-w-[760px]">
            <colgroup>
              <col class="w-[25%]" />
              <col class="w-[30%]" />
              <col class="w-[30%]" />
              <col class="w-[15%]" />
            </colgroup>
            <thead>
              <tr>
                <th>配置</th>
                <th>{{ t('service.componentDetail.defaultValue') }}</th>
                <th>{{ t('service.componentDetail.currentValue') }}</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="field in resourceFields" :key="field.key">
                <td class="text-foreground">{{ field.label }}</td>
                <td class="max-w-0 text-muted-foreground">
                  <AppTruncatedText :text="displayValue(field.base)" />
                </td>
                <td class="max-w-0">
                  <div v-if="editingResourceKey === field.key">
                    <AppInput v-model="editingResourceValue" />
                  </div>
                  <AppTruncatedText
                    v-else
                    :text="resourceDeleted ? '-' : displayValue(field.value)"
                    class="h-9 leading-9"
                    :class="
                      resourceDeleted || field.value !== field.base
                        ? 'text-[var(--orbit-signal-warning-ink)]'
                        : 'text-foreground'
                    "
                  />
                </td>
                <td class="app-table-actions">
                  <div v-if="editingResourceKey === field.key" class="flex h-9 items-center gap-2">
                    <button class="app-link-muted" @click="cancelResourceEdit">
                      {{ t('common.cancel') }}
                    </button>
                  </div>
                  <div v-else-if="!resourceDeleted" class="flex h-9 items-center gap-2">
                    <button class="app-link" @click="startResourceEdit(field)">
                      {{ t('common.edit') }}
                    </button>
                    <button
                      v-if="field.value !== field.base"
                      class="app-link-muted"
                      @click="resetResourceToVersion(field)"
                    >
                      {{ t('service.componentDetail.reset') }}
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </DetailInfoCard>

      <DetailInfoCard class="order-1" title="Endpoint">
        <AppEmptyState v-if="endpointRows.length === 0" size="compact" />
        <div v-else class="overflow-x-auto">
          <table class="app-data-table table-fixed min-w-[1080px]">
            <colgroup>
              <col class="w-[12%]" />
              <col class="w-[13%]" />
              <col class="w-[25%]" />
              <col class="w-[35%]" />
              <col class="w-[15%]" />
            </colgroup>
            <thead>
              <tr>
                <th>接口</th>
                <th>契约</th>
                <th>{{ t('service.componentDetail.defaultValue') }}</th>
                <th>{{ t('service.componentDetail.currentValue') }}</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="endpoint in endpointRows" :key="endpoint.identity">
                <td class="max-w-0 text-foreground">
                  <AppTruncatedText :text="endpoint.identity" />
                </td>
                <td>
                  <AppBadge variant="pill">{{ endpoint.protocol }}</AppBadge>
                  / {{ endpoint.container_port }}
                </td>
                <td class="max-w-0 text-muted-foreground">
                  <dl class="space-y-1">
                    <div
                      v-for="field in endpointFields(endpoint.protocol, endpoint.base.mode)"
                      :key="field.key"
                      class="flex min-w-0 gap-2"
                    >
                      <dt class="shrink-0">{{ field.label }}</dt>
                      <dd class="min-w-0">
                        <AppTruncatedText :text="displayValue(endpoint.base[field.key])" />
                      </dd>
                    </div>
                  </dl>
                </td>
                <td class="max-w-0">
                  <span v-if="endpoint.deleted" class="text-[var(--orbit-signal-warning-ink)]">
                    -
                  </span>
                  <dl v-else class="space-y-1">
                    <div
                      v-for="field in endpointFields(endpoint.protocol, endpoint.value.mode)"
                      :key="field.key"
                      class="flex min-w-0 gap-2"
                    >
                      <dt class="shrink-0 text-muted-foreground">{{ field.label }}</dt>
                      <dd
                        class="min-w-0"
                        :class="
                          endpoint.value[field.key] !== endpoint.base[field.key]
                            ? 'text-[var(--orbit-signal-warning-ink)]'
                            : 'text-foreground'
                        "
                      >
                        <AppTruncatedText :text="displayValue(endpoint.value[field.key])" />
                      </dd>
                    </div>
                  </dl>
                </td>
                <td class="app-table-actions">
                  <div class="flex h-9 items-center gap-2">
                    <button
                      v-if="!endpoint.deleted"
                      class="app-link"
                      @click="openEndpointDialog(endpoint)"
                    >
                      {{ t('common.edit') }}
                    </button>
                    <button
                      v-if="endpoint.deleted"
                      class="app-link"
                      @click="resetEndpointToVersion(endpoint)"
                    >
                      {{ t('service.componentDetail.reset') }}
                    </button>
                    <button
                      v-else-if="endpointHasChanges(endpoint)"
                      class="app-link-muted"
                      @click="resetEndpointToVersion(endpoint)"
                    >
                      {{ t('service.componentDetail.reset') }}
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </DetailInfoCard>

      <DetailInfoCard class="order-3" title="挂载">
        <AppEmptyState v-if="mountRows.length === 0" size="compact" />
        <div v-else class="overflow-x-auto">
          <table class="app-data-table min-w-[760px]">
            <thead>
              <tr>
                <th>{{ t('application.componentDetail.fields.sourceType') }}</th>
                <th>{{ t('application.componentDetail.fields.source') }}</th>
                <th>{{ t('application.componentDetail.fields.target') }}</th>
                <th>{{ t('application.componentDetail.fields.readOnly') }}</th>
                <th>{{ t('application.componentDetail.fields.shared') }}</th>
                <th class="w-48">{{ t('common.operation') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="mount in mountRows" :key="mount.target">
                <td class="min-w-28 text-foreground">
                  {{ mountTypeLabel(mount.source_type) }}
                </td>
                <td
                  class="min-w-56 break-all"
                  :class="
                    mount.deleted || mountHasChanges(mount)
                      ? 'text-[var(--orbit-signal-warning-ink)]'
                      : 'text-foreground'
                  "
                >
                  {{ mount.deleted ? '-' : displayValue(mount.values.source) }}
                </td>
                <td class="min-w-56 break-all text-foreground">
                  {{ mount.target }}
                </td>
                <td class="min-w-20 text-foreground">
                  {{
                    mount.source_type === 'controlled_file'
                      ? '-'
                      : mount.values.read_only
                        ? t('common.yes')
                        : t('common.no')
                  }}
                </td>
                <td>{{ mount.shared ? t('common.yes') : t('common.no') }}</td>
                <td class="app-table-actions w-36">
                  <div class="flex items-center gap-3">
                    <button
                      v-if="!mount.deleted"
                      class="app-link"
                      :disabled="operating"
                      @click="openMountDialog(mount)"
                    >
                      {{ t('common.edit') }}
                    </button>
                    <button
                      v-if="mount.deleted"
                      class="app-link"
                      :disabled="operating"
                      @click="resetMountToVersion(mount)"
                    >
                      {{ t('service.componentDetail.reset') }}
                    </button>
                    <button
                      v-else-if="mountHasChanges(mount)"
                      class="app-link-muted"
                      :disabled="operating"
                      @click="resetMountToVersion(mount)"
                    >
                      {{ t('service.componentDetail.reset') }}
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </DetailInfoCard>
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
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type {
    ServiceComponentDetailResp,
    ServiceResp,
  } from '@/gen/proto/orbit/v1/service/service';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { parseGroupAdd, validComponentUser } from '@/utils/componentIdentity';
  import ServiceComponentEndpointDialog from './components/ServiceComponentEndpointDialog.vue';
  import {
    componentEnvironmentListRows,
    componentEnvironmentRowsEqual,
    resetComponentEnvironmentRow,
    updateComponentEnvironmentRows,
    type ServiceComponentEnvironmentRow,
  } from './serviceComponentEnvironment';
  import {
    componentMountHasOverrides as mountHasChanges,
    resetComponentMount,
    type ServiceComponentMountRow,
  } from './serviceComponentMount';
  import ServiceComponentMountDialog from './ServiceComponentMountDialog.vue';
  import {
    buildServiceComponentEnvironmentPayload,
    buildServiceComponentOverlayDraft,
    buildServiceComponentOverlayPayload,
    emptyRuntimeOverlayDraft,
    endpointFields,
    endpointHasChanges,
    PULL_POLICY_VALUES,
    RESTART_POLICY_VALUES,
    runtimeFieldDiffers,
    type EndpointRow,
    type EndpointValues,
    type ResourceField,
    type RuntimeFieldKey,
    type RuntimeFieldState,
    type RuntimeOverlayDraft,
  } from './serviceComponentOverlay';

  type RuntimeFieldDefinition = {
    key: RuntimeFieldKey;
    label: string;
    kind: 'input' | 'textarea' | 'select';
    values: string[];
  };

  type RuntimeField = RuntimeFieldDefinition & {
    state: RuntimeFieldState;
  };

  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();

  const loading = ref(false);
  const operating = ref(false);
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

  function selectedProjectId() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      throw new Error('请先选择项目');
    }
    return projectId;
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
    if (!component || operating.value) {
      return;
    }
    operating.value = true;
    try {
      const currentProjectId = selectedProjectId();
      const currentServiceId = serviceId.value;
      const currentComponentId = componentId.value;
      const updated = await serviceApi.updateComponent(
        currentProjectId,
        currentServiceId,
        currentComponentId,
        buildServiceComponentEnvironmentPayload(component, environmentRows.value)
      );
      if (
        serviceId.value === currentServiceId &&
        componentId.value === currentComponentId &&
        projectStore.activeProjectId === currentProjectId &&
        detail.value
      ) {
        detail.value = { ...detail.value, service_component: updated };
        savedEnvironmentRows.value = environmentRows.value.map((row) => ({ ...row }));
      }
      toast.success(t('environment.saved'));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('environment.saveFailed'));
    } finally {
      operating.value = false;
    }
  }

  function startResourceEdit(field: ResourceField) {
    editingResourceKey.value = field.key;
    editingResourceValue.value = field.value;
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

  function displayValue(value: string) {
    return value || '-';
  }

  const runtimeFieldDefinitions = computed<RuntimeFieldDefinition[]>(() => [
    { key: 'user', label: t('application.componentDetail.fields.user'), kind: 'input', values: [] },
    {
      key: 'group_add',
      label: t('application.componentDetail.fields.groupAdd'),
      kind: 'input',
      values: [],
    },
    {
      key: 'pull_policy',
      label: t('application.componentDetail.fields.pullPolicy'),
      kind: 'select',
      values: PULL_POLICY_VALUES,
    },
    {
      key: 'restart_policy',
      label: t('application.componentDetail.fields.restartPolicy'),
      kind: 'select',
      values: RESTART_POLICY_VALUES,
    },
    {
      key: 'entrypoint',
      label: t('application.componentDetail.fields.containerEntrypoint'),
      kind: 'textarea',
      values: [],
    },
    {
      key: 'command',
      label: t('application.componentDetail.fields.command'),
      kind: 'textarea',
      values: [],
    },
  ]);

  const runtimeRows = computed<RuntimeField[]>(() =>
    runtimeFieldDefinitions.value.map((field) => ({ ...field, state: runtimeDraft[field.key] }))
  );

  function runtimeIdentityError(field: RuntimeField): string {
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

  function startRuntimeEdit(field: RuntimeField) {
    editingRuntimeKey.value = field.key;
    editingRuntimeValue.value = field.state.overridden ? field.state.value : field.state.base;
  }

  function cancelRuntimeEdit() {
    editingRuntimeKey.value = null;
    editingRuntimeValue.value = '';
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

  function resetRuntime(field: RuntimeField) {
    const state = runtimeDraft[field.key];
    state.value = '';
    state.overridden = false;
    cancelRuntimeEdit();
  }

  function mountTypeLabel(value: string): string {
    const labels: Record<string, string> = {
      directory: t('application.componentDetail.mountTypes.directory'),
      file: t('application.componentDetail.mountTypes.file'),
      named_volume: t('application.componentDetail.mountTypes.namedVolume'),
      controlled_file: t('application.componentDetail.mountTypes.controlledFile'),
    };
    return labels[value] ?? value;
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
      toast.error('请先选择项目');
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
        serviceId.value !== currentServiceId ||
        componentId.value !== currentComponentId ||
        projectStore.activeProjectId !== currentProjectId
      ) {
        return;
      }
      service.value = serviceValue;
      detail.value = value;
      applyDraft(value);
    } catch (error) {
      if (
        requestSeq !== loadRequestSeq ||
        serviceId.value !== currentServiceId ||
        componentId.value !== currentComponentId ||
        projectStore.activeProjectId !== currentProjectId
      ) {
        return;
      }
      toast.error(error instanceof Error ? error.message : '加载组件配置失败');
      await router.push(projectPath(currentProjectId, `/service/${currentServiceId}`));
    } finally {
      if (requestSeq === loadRequestSeq) {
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
    if (runtimeRows.value.some((field) => runtimeIdentityError(field))) {
      return;
    }
    operating.value = true;
    try {
      const currentProjectId = selectedProjectId();
      const currentServiceId = serviceId.value;
      const currentComponentId = componentId.value;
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
      if (
        serviceId.value === currentServiceId &&
        componentId.value === currentComponentId &&
        projectStore.activeProjectId === currentProjectId &&
        detail.value
      ) {
        const nextDetail: ServiceComponentDetailResp = {
          ...detail.value,
          service_component: updated,
        };
        detail.value = nextDetail;
        applyDraft(nextDetail);
      }
      toast.success('已保存，等待显式部署');
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '保存失败');
    } finally {
      operating.value = false;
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
    loadRequestSeq += 1;
  });
</script>
