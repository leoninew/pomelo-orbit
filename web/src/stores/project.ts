import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { projectApi } from '@/api/project/project';
import { ACTIVE_PROJECT_ID_KEY, ACTIVE_PROJECT_SUMMARY_KEY } from '@/constants/project';
import type {
  ProjectCreateReq,
  ProjectResp,
  ProjectSaveReq,
} from '@/gen/proto/orbit/v1/project/project';
import { useStorageStore } from '@/stores/storage';

type ProjectSummary = Pick<ProjectResp, 'id' | 'name'>;

export const useProjectStore = defineStore('project', () => {
  const storageStore = useStorageStore();
  const projects = ref<ProjectResp[]>([]);
  const activeProjectId = ref<string | null>(storageStore.getItem<string>(ACTIVE_PROJECT_ID_KEY));
  const activeProjectSummary = ref<ProjectSummary | null>(
    storageStore.getItem<ProjectSummary>(ACTIVE_PROJECT_SUMMARY_KEY)
  );
  const loading = ref(false);
  let loadedForUserId: string | null = null;
  let inflightLoad: { userId: string; promise: Promise<ProjectResp[]> } | null = null;
  let fetchRequestSeq = 0;
  let clearSeq = 0;

  const activeProject = computed(() =>
    projects.value.find((project) => project.id === activeProjectId.value)
  );
  const activeProjectName = computed(
    () =>
      activeProject.value?.name ??
      (activeProjectSummary.value?.id === activeProjectId.value
        ? activeProjectSummary.value.name
        : null)
  );
  const activeProjects = computed(() => projects.value.filter((project) => project.is_active));

  function clearActiveProject() {
    activeProjectId.value = null;
    activeProjectSummary.value = null;
    storageStore.removeItem(ACTIVE_PROJECT_ID_KEY);
    storageStore.removeItem(ACTIVE_PROJECT_SUMMARY_KEY);
  }

  function setActiveProject(project_id: string) {
    activeProjectId.value = project_id;
    storageStore.setItem(ACTIVE_PROJECT_ID_KEY, project_id);
    const project = projects.value.find((item) => item.id === project_id);
    if (project) {
      activeProjectSummary.value = { id: project.id, name: project.name };
    } else if (activeProjectSummary.value?.id !== project_id) {
      activeProjectSummary.value = null;
    }
    if (activeProjectSummary.value) {
      storageStore.setItem(ACTIVE_PROJECT_SUMMARY_KEY, activeProjectSummary.value);
    } else {
      storageStore.removeItem(ACTIVE_PROJECT_SUMMARY_KEY);
    }
  }

  function clearProjects() {
    fetchRequestSeq += 1;
    clearSeq += 1;
    loadedForUserId = null;
    inflightLoad = null;
    loading.value = false;
    projects.value = [];
    clearActiveProject();
  }

  function selectFallbackProject(items: ProjectResp[]) {
    const selectableProjects = items.filter((project) => project.is_active);
    if (selectableProjects.length === 0) {
      clearActiveProject();
      return;
    }
    if (
      activeProjectId.value &&
      selectableProjects.some((project) => project.id === activeProjectId.value)
    ) {
      setActiveProject(activeProjectId.value);
      return;
    }
    const firstActive = selectableProjects[0];
    if (firstActive) {
      setActiveProject(firstActive.id);
    }
  }

  async function fetchProjects(signal?: AbortSignal) {
    const requestSeq = ++fetchRequestSeq;
    loading.value = true;
    try {
      const resp = signal ? await projectApi.list(signal) : await projectApi.list();
      if (requestSeq !== fetchRequestSeq) {
        return projects.value;
      }
      projects.value = resp.items;
      selectFallbackProject(resp.items);
      return resp.items;
    } finally {
      if (requestSeq === fetchRequestSeq) {
        loading.value = false;
      }
    }
  }

  async function ensureProjectsLoaded(userId: string): Promise<ProjectResp[]> {
    if (loadedForUserId === userId) {
      return projects.value;
    }
    if (inflightLoad && inflightLoad.userId === userId) {
      return inflightLoad.promise;
    }
    const startClearSeq = clearSeq;
    const promise = fetchProjects().then((items) => {
      if (clearSeq === startClearSeq) {
        loadedForUserId = userId;
      }
      return items;
    });
    const entry = { userId, promise };
    inflightLoad = entry;
    try {
      return await promise;
    } finally {
      if (inflightLoad === entry) {
        inflightLoad = null;
      }
    }
  }

  async function createProject(data: ProjectCreateReq) {
    const project = await projectApi.create(data);
    await fetchProjects();
    return project;
  }

  async function updateProject(id: string, data: ProjectSaveReq) {
    const project = await projectApi.update(id, data);
    await fetchProjects();
    return project;
  }

  async function deprecateProject(id: string) {
    await projectApi.deprecate(id, {});
    await fetchProjects();
  }

  async function restoreProject(id: string) {
    await projectApi.restore(id, {});
    await fetchProjects();
  }

  async function deleteProject(id: string) {
    await projectApi.delete(id);
    await fetchProjects();
  }

  return {
    projects,
    activeProjectId,
    activeProject,
    activeProjectName,
    activeProjects,
    loading,
    fetchProjects,
    ensureProjectsLoaded,
    setActiveProject,
    clearProjects,
    createProject,
    updateProject,
    deprecateProject,
    restoreProject,
    deleteProject,
  };
});
