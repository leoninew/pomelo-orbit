import { computed, ref } from 'vue';
import type { EnvironmentVariableListRow } from '@/components/environment/environmentVariableList';
import type { ServiceComponentDetailResp } from '@/gen/proto/orbit/v1/service/service';
import {
  componentEnvironmentListRows,
  componentEnvironmentRowsEqual,
  resetComponentEnvironmentRow,
  updateComponentEnvironmentRows,
  type ServiceComponentEnvironmentRow,
} from './serviceComponentEnvironment';
import { resetComponentMount, type ServiceComponentMountRow } from './serviceComponentMount';
import {
  buildServiceComponentOverlayDraft,
  buildServiceComponentOverlayPayload,
  type EndpointRow,
  type EndpointValues,
  type ResourceField,
} from './serviceComponentOverlay';
import { useServiceComponentRuntimeEditor } from './useServiceComponentRuntimeEditor';

export function useServiceComponentOverlayEditors() {
  const runtime = useServiceComponentRuntimeEditor();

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

  const resourceDeleted = ref(false);
  const resourceFields = ref<ResourceField[]>([]);
  const editingResourceKey = ref<ResourceField['key'] | null>(null);
  const editingResourceValue = ref('');

  function applyDraft(value: ServiceComponentDetailResp) {
    const next = buildServiceComponentOverlayDraft(value);
    runtime.applyRuntimeDraft(next.runtimeDraft);
    environmentRows.value = next.environmentRows;
    savedEnvironmentRows.value = next.environmentRows.map((row) => ({ ...row }));
    mountRows.value = next.mountRows;
    endpointRows.value = next.endpointRows;
    resourceDeleted.value = next.resourceDeleted;
    resourceFields.value = next.resourceFields;
  }

  function markEnvironmentSaved() {
    savedEnvironmentRows.value = environmentRows.value.map((row) => ({ ...row }));
  }

  function updateEnvironmentRows(rows: EnvironmentVariableListRow[]) {
    environmentRows.value = updateComponentEnvironmentRows(environmentRows.value, rows);
  }

  function resetEnvironmentRow(editorRow: EnvironmentVariableListRow) {
    environmentRows.value = resetComponentEnvironmentRow(environmentRows.value, editorRow.id);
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

  function resetEditingState() {
    runtime.cancelRuntimeEdit();
    cancelResourceEdit();
    closeMountDialog();
    closeEndpointDialog();
  }

  function prepareSavePayload() {
    runtime.commitRuntimeEdit();
    commitResourceEdit();
    if (!runtime.focusFirstInvalidRuntime()) {
      return null;
    }
    return buildServiceComponentOverlayPayload({
      runtimeDraft: runtime.runtimeDraft,
      environmentRows: environmentRows.value,
      mountRows: mountRows.value,
      endpointRows: endpointRows.value,
      resourceDeleted: resourceDeleted.value,
      resourceFields: resourceFields.value,
    });
  }

  return {
    environmentRows,
    environmentEditorRows,
    savedEnvironmentEditorRows,
    environmentDefaultValues,
    deletedEnvironmentRowIds,
    resettableEnvironmentRowIds,
    environmentDirty,
    mountRows,
    mountDialogOpen,
    editingMount,
    endpointRows,
    endpointDialogOpen,
    editingEndpointRow,
    runtimeRows: runtime.runtimeRows,
    editingRuntimeKey: runtime.editingRuntimeKey,
    editingRuntimeValue: runtime.editingRuntimeValue,
    resourceDeleted,
    resourceFields,
    editingResourceKey,
    editingResourceValue,
    applyDraft,
    markEnvironmentSaved,
    resetEditingState,
    updateEnvironmentRows,
    resetEnvironmentRow,
    startResourceEdit,
    cancelResourceEdit,
    resetResourceToVersion,
    resetResourcesToVersion,
    openMountDialog,
    saveMountDialog,
    resetMountToVersion,
    openEndpointDialog,
    setEndpointDialogOpen,
    saveEndpointDialog,
    resetEndpointToVersion,
    runtimeIdentityError: runtime.runtimeIdentityError,
    startRuntimeEdit: runtime.startRuntimeEdit,
    cancelRuntimeEdit: runtime.cancelRuntimeEdit,
    resetRuntime: runtime.resetRuntime,
    prepareSavePayload,
  };
}
