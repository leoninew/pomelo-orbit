import { computed, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { parseGroupAdd, validComponentUser } from '@/utils/componentIdentity';
import type { RuntimeRowItem } from './components/ServiceComponentRuntimeCard.vue';
import {
  emptyRuntimeOverlayDraft,
  PULL_POLICY_VALUES,
  RESTART_POLICY_VALUES,
  type RuntimeFieldKey,
  type RuntimeOverlayDraft,
} from './serviceComponentOverlay';

export function useServiceComponentRuntimeEditor() {
  const { t } = useI18n();

  const runtimeDraft = reactive<RuntimeOverlayDraft>(emptyRuntimeOverlayDraft());
  const editingRuntimeKey = ref<RuntimeFieldKey | null>(null);
  const editingRuntimeValue = ref('');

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

  function applyRuntimeDraft(next: RuntimeOverlayDraft) {
    for (const key of Object.keys(runtimeDraft) as RuntimeFieldKey[]) {
      Object.assign(runtimeDraft[key], next[key]);
    }
  }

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

  function focusFirstInvalidRuntime(): boolean {
    const invalidRuntime = runtimeRows.value.find((field) => Boolean(runtimeIdentityError(field)));
    if (!invalidRuntime) {
      return true;
    }
    editingRuntimeKey.value = invalidRuntime.key;
    editingRuntimeValue.value = invalidRuntime.state.overridden
      ? invalidRuntime.state.value
      : invalidRuntime.state.base;
    return false;
  }

  return {
    runtimeDraft,
    runtimeRows,
    editingRuntimeKey,
    editingRuntimeValue,
    applyRuntimeDraft,
    runtimeIdentityError,
    commitRuntimeEdit,
    startRuntimeEdit,
    cancelRuntimeEdit,
    resetRuntime,
    focusFirstInvalidRuntime,
  };
}
