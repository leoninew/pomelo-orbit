import { computed, reactive, ref } from 'vue';
import type { Router } from 'vue-router';
import { applicationApi } from '@/api/application/application';
import type { useToast } from '@/composables/useToast';
import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
import type { VersionResp } from '@/gen/proto/orbit/v1/application/version';
import { projectPath } from '@/router/projectScope';
import {
  resolveVersionTreeSelection,
  type VersionTreeLoadState,
  type VersionTreeSelection,
} from './versionTree';

export interface UseApplicationDetailExplorerOptions {
  applicationId: () => string;
  projectId: () => string | null;
  versionsOnly: () => boolean;
  router: Router;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

function clearRecordMap<T extends Record<string, unknown>>(target: T) {
  for (const key of Object.keys(target)) {
    delete target[key];
  }
}

export function useApplicationDetailExplorer(options: UseApplicationDetailExplorerOptions) {
  const {
    applicationId: getApplicationId,
    projectId: getProjectId,
    versionsOnly: isVersionsOnly,
    router,
    t,
    toast,
  } = options;

  const basicInfoLoading = ref(false);
  const versionListLoading = ref(false);
  let active = true;
  let appRequestSeq = 0;
  let versionsRequestSeq = 0;
  let detailGeneration = 0;

  function isActive(): boolean {
    return active;
  }

  function isCurrentAppContext(projectId: string, currentAppId: string): boolean {
    return active && getProjectId() === projectId && getApplicationId() === currentAppId;
  }

  const application = ref<ApplicationResp>();
  const versions = ref<VersionResp[]>([]);
  const versionSearchText = ref('');
  const expandedVersionId = ref('');
  const versionDetails = reactive<Record<string, VersionResp>>({});
  const versionDetailLoadState = reactive<Record<string, VersionTreeLoadState>>({});
  const selection = ref<VersionTreeSelection>();
  const versionListError = ref(false);
  const selectedVersion = computed(() =>
    selection.value ? versionDetails[selection.value.versionId] : undefined
  );
  const selectedComponent = computed(() =>
    selectedVersion.value?.components.find(
      (component) => component.id === selection.value?.componentId
    )
  );
  const selectedDetailState = computed(() =>
    selection.value ? versionDetailLoadState[selection.value.versionId] : undefined
  );
  const versionPagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const versionTotalPages = computed(() =>
    Math.ceil(versionPagination.total / versionPagination.pageSize)
  );

  function resetState() {
    detailGeneration += 1;
    application.value = undefined;
    versions.value = [];
    versionSearchText.value = '';
    expandedVersionId.value = '';
    selection.value = undefined;
    versionListError.value = false;
    versionPagination.current = 1;
    versionPagination.total = 0;
    clearRecordMap(versionDetails);
    clearRecordMap(versionDetailLoadState);
  }

  async function fetchApplication(): Promise<boolean> {
    const requestSeq = ++appRequestSeq;
    const projectId = getProjectId();
    const currentAppId = getApplicationId();
    if (!currentAppId) {
      application.value = undefined;
      basicInfoLoading.value = false;
      return false;
    }
    if (!projectId) {
      application.value = undefined;
      basicInfoLoading.value = false;
      toast.error(t('application.toast.selectProjectRequired'));
      return false;
    }
    basicInfoLoading.value = true;
    try {
      const data = await applicationApi.get(projectId, currentAppId);
      if (
        !active ||
        requestSeq !== appRequestSeq ||
        getProjectId() !== projectId ||
        getApplicationId() !== currentAppId
      ) {
        return false;
      }
      application.value = data;
      return true;
    } catch {
      if (
        !active ||
        requestSeq !== appRequestSeq ||
        getProjectId() !== projectId ||
        getApplicationId() !== currentAppId
      ) {
        return false;
      }
      toast.error(t('application.toast.loadDetailFailed'));
      if (!isVersionsOnly()) {
        await router.push(projectPath(projectId, '/applications'));
      }
      return false;
    } finally {
      if (requestSeq === appRequestSeq) {
        basicInfoLoading.value = false;
      }
    }
  }

  function goToApplications() {
    const projectId = getProjectId();
    void router.push(projectId ? projectPath(projectId, '/applications') : '/projects');
  }

  function expandVersion(versionId: string) {
    expandedVersionId.value = versionId;
  }

  async function loadVersionDetails(versionId: string) {
    const state = versionDetailLoadState[versionId];
    if (state === 'loading' || state === 'loaded') {
      return;
    }
    const projectId = getProjectId();
    if (!projectId) {
      return;
    }
    const generation = detailGeneration;
    versionDetailLoadState[versionId] = 'loading';
    try {
      const version = await applicationApi.getVersion(projectId, versionId);
      if (!active || generation !== detailGeneration || getProjectId() !== projectId) {
        if (versionDetailLoadState[versionId] === 'loading') {
          delete versionDetailLoadState[versionId];
        }
        return;
      }
      versionDetails[versionId] = version;
      versionDetailLoadState[versionId] = 'loaded';
    } catch {
      if (!active || generation !== detailGeneration || getProjectId() !== projectId) {
        if (versionDetailLoadState[versionId] === 'loading') {
          delete versionDetailLoadState[versionId];
        }
        return;
      }
      versionDetailLoadState[versionId] = 'error';
    }
  }

  async function loadVersions(preferredSelection = selection.value) {
    const requestSeq = ++versionsRequestSeq;
    const projectId = getProjectId();
    const currentAppId = getApplicationId();
    if (!projectId || !currentAppId) {
      versionListLoading.value = false;
      return;
    }
    versionListError.value = false;
    versionListLoading.value = true;
    try {
      let resp = await applicationApi.listVersions(projectId, currentAppId, {
        page: versionPagination.current,
        per_page: versionPagination.pageSize,
        search: versionSearchText.value.trim() || undefined,
      });
      if (
        !active ||
        requestSeq !== versionsRequestSeq ||
        getProjectId() !== projectId ||
        getApplicationId() !== currentAppId
      ) {
        return;
      }
      if (resp.total > 0 && resp.items.length === 0 && resp.page > 1) {
        versionPagination.current = Math.max(1, resp.pages);
        resp = await applicationApi.listVersions(projectId, currentAppId, {
          page: versionPagination.current,
          per_page: versionPagination.pageSize,
          search: versionSearchText.value.trim() || undefined,
        });
        if (
          !active ||
          requestSeq !== versionsRequestSeq ||
          getProjectId() !== projectId ||
          getApplicationId() !== currentAppId
        ) {
          return;
        }
      }
      versionPagination.total = resp.total;
      versionPagination.current = resp.page;
      versionPagination.pageSize = resp.per_page;
      versions.value = resp.items;
      selection.value = resolveVersionTreeSelection(resp.items, preferredSelection);
      if (!resp.items.some((version) => version.id === expandedVersionId.value)) {
        expandedVersionId.value = '';
      }
      if (selection.value) {
        expandVersion(selection.value.versionId);
        void loadVersionDetails(selection.value.versionId);
      }
    } catch {
      if (
        !active ||
        requestSeq !== versionsRequestSeq ||
        getProjectId() !== projectId ||
        getApplicationId() !== currentAppId
      ) {
        return;
      }
      versionListError.value = true;
      toast.error(t('application.toast.loadVersionsFailed'));
    } finally {
      if (requestSeq === versionsRequestSeq) {
        versionListLoading.value = false;
      }
    }
  }

  function selectNode(node: VersionTreeSelection) {
    selection.value = node;
    expandVersion(node.versionId);
    void loadVersionDetails(node.versionId);
  }

  function toggleVersionComponents(versionId: string) {
    if (expandedVersionId.value === versionId) {
      expandedVersionId.value = '';
      if (selection.value?.versionId === versionId && selection.value.componentId) {
        selection.value = { versionId };
      }
      return;
    }
    selectNode({ versionId });
  }

  function updateVersion(version: VersionResp) {
    versionDetails[version.id] = version;
    versionDetailLoadState[version.id] = 'loaded';
    versions.value = versions.value.map((item) => (item.id === version.id ? version : item));
  }

  function handleVersionSearch() {
    versionPagination.current = 1;
    void loadVersions();
  }

  function handleVersionPageChange(page: number) {
    versionPagination.current = page;
    void loadVersions();
  }

  function handleVersionPageSizeChange(pageSize: number) {
    versionPagination.pageSize = pageSize;
    versionPagination.current = 1;
    void loadVersions();
  }

  async function showCreatedVersion(version: VersionResp) {
    updateVersion(version);
    versionSearchText.value = '';
    versionPagination.current = 1;
    await loadVersions({ versionId: version.id });
  }

  async function loadPage() {
    const loaded = await fetchApplication();
    if (loaded) {
      await loadVersions();
    }
  }

  function dispose() {
    active = false;
    appRequestSeq += 1;
    versionsRequestSeq += 1;
    detailGeneration += 1;
  }

  return {
    basicInfoLoading,
    versionListLoading,
    application,
    versions,
    versionSearchText,
    expandedVersionId,
    versionDetails,
    versionDetailLoadState,
    selection,
    versionListError,
    selectedVersion,
    selectedComponent,
    selectedDetailState,
    versionPagination,
    versionTotalPages,
    isActive,
    isCurrentAppContext,
    resetState,
    goToApplications,
    loadVersions,
    loadVersionDetails,
    selectNode,
    toggleVersionComponents,
    updateVersion,
    handleVersionSearch,
    handleVersionPageChange,
    handleVersionPageSizeChange,
    showCreatedVersion,
    loadPage,
    dispose,
  };
}
