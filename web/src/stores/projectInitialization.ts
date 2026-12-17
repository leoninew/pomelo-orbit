import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { projectInitializationApi } from '@/api/project/initialization';
import type {
  ProjectInitializationEnvironmentReq,
  ProjectInitializationSSHCommandResp,
  ProjectInitializationStatusResp,
} from '@/gen/proto/orbit/v1/project_initialization/project_initialization';

export const READY_INITIALIZATION_STATUS = 'ready';

export const useProjectInitializationStore = defineStore('projectInitialization', () => {
  const statuses = ref<Record<string, ProjectInitializationStatusResp>>({});
  const inflightCount = ref(0);
  const loading = computed(() => inflightCount.value > 0);
  const inflight = new Map<string, Promise<ProjectInitializationStatusResp>>();
  const projectVersions = new Map<string, number>();
  let globalVersion = 0;

  function versionFor(projectId: string): number {
    return projectVersions.get(projectId) ?? 0;
  }

  function bumpProjectVersion(projectId: string): number {
    const next = versionFor(projectId) + 1;
    projectVersions.set(projectId, next);
    return next;
  }

  function statusFor(projectId: string) {
    return statuses.value[projectId];
  }

  function clear(projectId?: string) {
    if (!projectId) {
      globalVersion += 1;
      projectVersions.clear();
      statuses.value = {};
      inflight.clear();
      return;
    }
    bumpProjectVersion(projectId);
    const next = { ...statuses.value };
    delete next[projectId];
    statuses.value = next;
    inflight.delete(projectId);
  }

  async function fetchStatus(projectId: string) {
    const pending = inflight.get(projectId);
    if (pending) {
      return pending;
    }
    const capturedGlobal = globalVersion;
    const capturedProject = versionFor(projectId);
    inflightCount.value += 1;
    const request = projectInitializationApi
      .getStatus(projectId)
      .then((status) => {
        if (capturedGlobal === globalVersion && capturedProject === versionFor(projectId)) {
          statuses.value = { ...statuses.value, [projectId]: status };
        }
        return status;
      })
      .finally(() => {
        if (inflight.get(projectId) === request) {
          inflight.delete(projectId);
        }
        inflightCount.value = Math.max(0, inflightCount.value - 1);
      });
    inflight.set(projectId, request);
    return request;
  }

  async function ensureStatus(projectId: string) {
    return statuses.value[projectId] ?? fetchStatus(projectId);
  }

  function commitMutationStatus(
    projectId: string,
    status: ProjectInitializationStatusResp,
    capturedGlobal: number,
    capturedProject: number
  ) {
    if (capturedGlobal !== globalVersion || capturedProject !== versionFor(projectId)) {
      return;
    }
    bumpProjectVersion(projectId);
    inflight.delete(projectId);
    statuses.value = { ...statuses.value, [projectId]: status };
  }

  async function saveEnvironment(projectId: string, input: ProjectInitializationEnvironmentReq) {
    const capturedGlobal = globalVersion;
    const capturedProject = versionFor(projectId);
    const status = await projectInitializationApi.saveEnvironment(projectId, input);
    commitMutationStatus(projectId, status, capturedGlobal, capturedProject);
    return status;
  }

  async function prepareSSHEnvironment(
    projectId: string,
    input: ProjectInitializationEnvironmentReq
  ): Promise<ProjectInitializationSSHCommandResp> {
    const capturedGlobal = globalVersion;
    const capturedProject = versionFor(projectId);
    const result = await projectInitializationApi.prepareSSHEnvironment(projectId, input);
    if (result.status) {
      commitMutationStatus(projectId, result.status, capturedGlobal, capturedProject);
    }
    return result;
  }

  async function probeEnvironment(projectId: string) {
    const capturedGlobal = globalVersion;
    const capturedProject = versionFor(projectId);
    const status = await projectInitializationApi.probeEnvironment(projectId);
    commitMutationStatus(projectId, status, capturedGlobal, capturedProject);
    return status;
  }

  async function createGateway(
    projectId: string,
    input: Parameters<typeof projectInitializationApi.createGateway>[1]
  ) {
    const capturedGlobal = globalVersion;
    const capturedProject = versionFor(projectId);
    const status = await projectInitializationApi.createGateway(projectId, input);
    commitMutationStatus(projectId, status, capturedGlobal, capturedProject);
    return status;
  }

  return {
    statuses,
    loading,
    statusFor,
    clear,
    fetchStatus,
    ensureStatus,
    saveEnvironment,
    prepareSSHEnvironment,
    probeEnvironment,
    createGateway,
  };
});
