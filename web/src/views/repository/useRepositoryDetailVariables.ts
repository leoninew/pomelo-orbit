import { computed, ref, type ComputedRef, type Ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { repositoryApi } from '@/api/repository/repository';
import { useToast } from '@/composables/useToast';
import type { VariableDeclarationReq, VariableResp } from '@/gen/proto/orbit/v1/common/common';
import type { RepositoryResp } from '@/gen/proto/orbit/v1/repository/repository';
import { useProjectStore } from '@/stores/project';
import { effectiveVariableValue, toVariableDeclarationRequest } from '@/utils/variableDeclaration';
import type { RepositoryVariableDraft } from './components/RepositoryVariableDialog.vue';

interface UseRepositoryDetailVariablesOptions {
  repository: Ref<RepositoryResp | undefined>;
  repositoryId: ComputedRef<string>;
  operating: Ref<boolean>;
  executeOp: <T>(fn: (signal: AbortSignal) => Promise<T>) => Promise<T | undefined>;
  isCurrentContext: (projectId: string, targetRepoId: string) => boolean;
}

export function useRepositoryDetailVariables(options: UseRepositoryDetailVariablesOptions) {
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();

  const isAddVariableDialogOpen = ref(false);
  const addVariableSubmitError = ref('');

  const isEditVariableDialogOpen = ref(false);
  const editVariableSubmitError = ref('');
  const editingVariableDraft = ref<RepositoryVariableDraft | null>(null);

  const repositoryVariables = computed(() => options.repository.value?.variables ?? []);
  const existingVariableNames = computed(() =>
    repositoryVariables.value.map((variable) => variable.name)
  );
  const repositoryCustomVariables = computed(() =>
    repositoryVariables.value
      .filter((variable) => variable.editable && variable.configuration)
      .map((variable) =>
        toVariableDeclarationRequest({
          name: variable.name,
          description: variable.configuration?.description || '',
          default: variable.configuration?.default,
          value: variable.configuration?.value,
          secret: variable.configuration?.secret || false,
          source: 'repository_custom',
          editable: true,
          stage_id: '',
        })
      )
  );

  function normalizeValue(value: unknown): string {
    return value == null ? '' : String(value);
  }

  function resetVariableState() {
    isAddVariableDialogOpen.value = false;
    addVariableSubmitError.value = '';
    isEditVariableDialogOpen.value = false;
    editVariableSubmitError.value = '';
    editingVariableDraft.value = null;
  }

  function variableOverridesWith(nextVariable?: VariableDeclarationReq) {
    const next = repositoryCustomVariables.value.filter(
      (variable) => variable.name !== nextVariable?.name
    );
    const requests = next.map(toVariableDeclarationRequest);
    return nextVariable ? [...requests, nextVariable] : requests;
  }

  function openAddVariableDialog() {
    if (options.operating.value) {
      return;
    }
    addVariableSubmitError.value = '';
    isAddVariableDialogOpen.value = true;
  }

  function handleAddVariableDialogOpenChange(open: boolean) {
    if (!open && options.operating.value) {
      return;
    }
    isAddVariableDialogOpen.value = open;
    if (!open) {
      addVariableSubmitError.value = '';
    }
  }

  function openEditVariableDialog(variable: VariableResp) {
    if (options.operating.value || !variable.editable || !variable.configuration) {
      return;
    }
    editingVariableDraft.value = {
      name: variable.name,
      value: normalizeValue(effectiveVariableValue(variable.configuration)),
      description: variable.configuration.description,
      secret: variable.configuration.secret,
    };
    editVariableSubmitError.value = '';
    isEditVariableDialogOpen.value = true;
  }

  function handleEditVariableDialogOpenChange(open: boolean) {
    if (!open && options.operating.value) {
      return;
    }
    isEditVariableDialogOpen.value = open;
    if (!open) {
      editVariableSubmitError.value = '';
      editingVariableDraft.value = null;
    }
  }

  async function handleAddVariableOk(payload: RepositoryVariableDraft) {
    if (options.operating.value) {
      return;
    }
    addVariableSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    const targetRepoId = options.repositoryId.value;
    if (!projectId) {
      addVariableSubmitError.value = t('repository.selectProjectFirst');
      return;
    }
    try {
      await options.executeOp(async () => {
        const nextVariable: VariableDeclarationReq = {
          name: payload.name,
          description: payload.description,
          default: undefined,
          value: payload.value,
          secret: payload.secret,
          source: 'repository_custom',
          editable: true,
          stage_id: '',
        };
        const updated = await repositoryApi.update(projectId, targetRepoId, {
          variable_overrides: { items: variableOverridesWith(nextVariable) },
        });
        if (!options.isCurrentContext(projectId, targetRepoId)) {
          return;
        }
        options.repository.value = updated;
        toast.success(t('repository.variables.addSuccess'));
        isAddVariableDialogOpen.value = false;
      });
    } catch (error: unknown) {
      if (!options.isCurrentContext(projectId, targetRepoId)) {
        return;
      }
      addVariableSubmitError.value =
        error instanceof Error ? error.message : t('repository.variables.addFailed');
    }
  }

  async function handleEditVariableOk(payload: RepositoryVariableDraft) {
    if (options.operating.value) {
      return;
    }
    editVariableSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    const targetRepoId = options.repositoryId.value;
    if (!projectId) {
      editVariableSubmitError.value = t('repository.selectProjectFirst');
      return;
    }
    const current = repositoryCustomVariables.value.find(
      (variable) => variable.name === payload.name
    );
    if (!current) {
      editVariableSubmitError.value = t('repository.variables.targetMissing');
      return;
    }
    try {
      await options.executeOp(async () => {
        const updated = await repositoryApi.update(projectId, targetRepoId, {
          variable_overrides: {
            items: variableOverridesWith(
              toVariableDeclarationRequest({
                ...current,
                value: payload.value,
                description: payload.description,
                secret: payload.secret,
              })
            ),
          },
        });
        if (!options.isCurrentContext(projectId, targetRepoId)) {
          return;
        }
        options.repository.value = updated;
        toast.success(t('repository.variables.updateSuccess'));
        isEditVariableDialogOpen.value = false;
        editingVariableDraft.value = null;
      });
    } catch (error: unknown) {
      if (!options.isCurrentContext(projectId, targetRepoId)) {
        return;
      }
      editVariableSubmitError.value =
        error instanceof Error ? error.message : t('repository.variables.updateFailed');
    }
  }

  async function deleteVariable(variable: VariableResp) {
    if (options.operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const targetRepoId = options.repositoryId.value;
    if (!projectId) {
      toast.error(t('repository.selectProjectFirst'));
      return;
    }
    try {
      await options.executeOp(async () => {
        const updated = await repositoryApi.update(projectId, targetRepoId, {
          variable_overrides: {
            items: repositoryCustomVariables.value
              .filter((item) => item.name !== variable.name)
              .map(toVariableDeclarationRequest),
          },
        });
        if (!options.isCurrentContext(projectId, targetRepoId)) {
          return;
        }
        options.repository.value = updated;
        toast.success(t('repository.variables.resetSuccess'));
      });
    } catch (error: unknown) {
      if (!options.isCurrentContext(projectId, targetRepoId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('repository.variables.resetFailed'));
    }
  }

  return {
    isAddVariableDialogOpen,
    addVariableSubmitError,
    isEditVariableDialogOpen,
    editVariableSubmitError,
    editingVariableDraft,
    repositoryVariables,
    existingVariableNames,
    resetVariableState,
    openAddVariableDialog,
    handleAddVariableDialogOpenChange,
    openEditVariableDialog,
    handleEditVariableDialogOpenChange,
    handleAddVariableOk,
    handleEditVariableOk,
    deleteVariable,
  };
}
