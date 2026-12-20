<template>
  <div class="home-workspace space-y-8">
    <div class="home-overview">
      <button
        v-for="(card, index) in overviewCards"
        :key="card.key"
        type="button"
        :aria-label="t('home.metricCardAria', { label: card.label, value: card.value })"
        :data-accent="card.accent"
        class="home-metric text-left"
        @click="router.push(card.path)"
      >
        <div class="home-metric-copy">
          <span class="home-metric-tick" aria-hidden="true" />
          <p class="text-sm text-muted-foreground">{{ card.label }}</p>
          <span class="home-metric-value text-metric font-semibold tabular-nums text-foreground">
            {{ card.value }}
          </span>
          <span class="text-sm text-muted-foreground">{{ card.description }}</span>
        </div>
        <img :src="cardImages[index]" alt="" aria-hidden="true" class="home-metric-image" />
      </button>
    </div>

    <div class="home-records">
      <section class="app-detail-card min-w-0">
        <div class="app-section-header home-record-header">
          <h2 class="app-detail-section-title">{{ t('home.recentBuilds') }}</h2>
          <button
            type="button"
            class="home-view-all app-link inline-flex items-center gap-1"
            @click="openSection('/pipeline-run')"
          >
            {{ t('common.viewAll') }}
            <ArrowRight class="size-4" aria-hidden="true" />
          </button>
        </div>
        <AppLoadingState v-if="buildsStatus === 'loading'" />
        <div
          v-else-if="buildsStatus === 'error'"
          class="flex flex-col items-center gap-3 py-16 text-center text-destructive"
          role="alert"
        >
          <p class="text-sm">{{ buildsError || t('home.loadFailed') }}</p>
          <button type="button" class="app-button" @click="retryBuilds">
            {{ t('common.retry') }}
          </button>
        </div>
        <AppEmptyState v-else-if="recentRuns.length === 0" :message="t('home.noBuilds')" />
        <div v-else class="overflow-x-auto">
          <table class="home-record-table app-data-table table-fixed">
            <colgroup>
              <col class="w-[46%]" />
              <col class="w-[22%]" />
              <col class="w-[32%]" />
            </colgroup>
            <thead>
              <tr>
                <th>{{ t('home.repository') }}</th>
                <th>{{ t('common.createdAt') }}</th>
                <th>{{ t('common.status') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="run in recentRuns" :key="run.id">
                <td class="overflow-hidden">
                  <div class="flex min-w-0 items-center gap-2">
                    <FolderGit2 class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                    <AppTruncatedText :text="run.repository_name" class="min-w-0" as-child>
                      <button
                        type="button"
                        class="app-link home-entity-link"
                        @click="openRepository(run.repository_id)"
                      >
                        {{ run.repository_name }}
                      </button>
                    </AppTruncatedText>
                  </div>
                </td>
                <td>
                  <AppTableTime :time="run.created_at" />
                </td>
                <td>
                  <AppBadge variant="status" :tone="statusTone(run.status)">
                    {{ run.status }}
                  </AppBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section class="app-detail-card min-w-0">
        <div class="app-section-header home-record-header">
          <h2 class="app-detail-section-title">{{ t('home.recentDeploys') }}</h2>
          <button
            type="button"
            class="home-view-all app-link inline-flex items-center gap-1"
            @click="openSection('/deployments')"
          >
            {{ t('common.viewAll') }}
            <ArrowRight class="size-4" aria-hidden="true" />
          </button>
        </div>
        <AppLoadingState v-if="deploysStatus === 'loading'" />
        <div
          v-else-if="deploysStatus === 'error'"
          class="flex flex-col items-center gap-3 py-16 text-center text-destructive"
          role="alert"
        >
          <p class="text-sm">{{ deploysError || t('home.loadFailed') }}</p>
          <button type="button" class="app-button" @click="retryDeploys">
            {{ t('common.retry') }}
          </button>
        </div>
        <AppEmptyState v-else-if="recentDeploys.length === 0" :message="t('home.noDeploys')" />
        <div v-else class="overflow-x-auto">
          <table class="home-record-table app-data-table table-fixed">
            <colgroup>
              <col class="w-[46%]" />
              <col class="w-[22%]" />
              <col class="w-[32%]" />
            </colgroup>
            <thead>
              <tr>
                <th>{{ t('home.application') }}</th>
                <th>{{ t('home.startTime') }}</th>
                <th>{{ t('common.status') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="deployment in recentDeploys" :key="deployment.id">
                <td class="overflow-hidden">
                  <div class="flex min-w-0 items-center gap-2">
                    <Server class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                    <AppTruncatedText :text="deployment.application_name" class="min-w-0" as-child>
                      <button
                        type="button"
                        class="app-link home-entity-link"
                        @click="openApplication(deployment.application_id)"
                      >
                        {{ deployment.application_name }}
                      </button>
                    </AppTruncatedText>
                  </div>
                </td>
                <td>
                  <AppTableTime :time="deployment.started_at" />
                </td>
                <td>
                  <AppBadge variant="status" :tone="statusTone(deployment.status)">
                    {{ deployment.status }}
                  </AppBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { ArrowRight, FolderGit2, Server } from '@lucide/vue';
  import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
  import { useRouter } from 'vue-router';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import { deploymentApi } from '@/api/deployment/deployment';
  import { pipelineRunApi } from '@/api/pipeline_run/pipeline_run';
  import { repositoryApi } from '@/api/repository/repository';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import { useToast } from '@/composables/useToast';
  import { useAuthStore } from '@/stores/auth';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import type { DeploymentResp } from '@/gen/proto/orbit/v1/deployment/deployment';
  import type { PipelineRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
  import { statusTone } from '@/utils/status';
  import { getTodayStart } from '@/utils/time';
  import image1 from '@/assets/images/1.png';
  import image2 from '@/assets/images/2.png';
  import image3 from '@/assets/images/3.png';
  import image4 from '@/assets/images/4.png';

  type SectionStatus = 'idle' | 'loading' | 'success' | 'error';

  const router = useRouter();
  const toast = useToast();
  const authStore = useAuthStore();
  const projectStore = useProjectStore();
  const { t } = useI18n({ useScope: 'global' });

  const pipelineStats = reactive({ projectCount: 0, todayRuns: 0 });
  const deploymentStats = reactive({ applicationCount: 0, todayDeploys: 0 });
  const recentRuns = ref<PipelineRunResp[]>([]);
  const recentDeploys = ref<DeploymentResp[]>([]);

  const buildsStatus = ref<SectionStatus>('idle');
  const buildsError = ref('');
  const deploysStatus = ref<SectionStatus>('idle');
  const deploysError = ref('');

  let active = true;
  let bootstrapped = false;
  let loadedProjectId: string | null | undefined;
  let projectsSeq = 0;
  let buildsSeq = 0;
  let deploysSeq = 0;
  let userAbort: AbortController | undefined;
  let projectsAbort: AbortController | undefined;
  let buildsAbort: AbortController | undefined;
  let deploysAbort: AbortController | undefined;

  const cardImages = [image1, image2, image3, image4];

  const overviewCards = computed(() => {
    const projectId = projectStore.activeProjectId;
    const to = (subPath: string) => (projectId ? projectPath(projectId, subPath) : '/projects');
    return [
      {
        key: 'repositories',
        label: t('home.repositories'),
        value: pipelineStats.projectCount,
        description: t('home.repositoriesDesc'),
        path: to('/repository'),
        accent: 'brand',
      },
      {
        key: 'todayBuilds',
        label: t('home.todayBuilds'),
        value: pipelineStats.todayRuns,
        description: t('home.todayBuildsDesc'),
        path: to('/pipeline-run'),
        accent: 'info',
      },
      {
        key: 'applications',
        label: t('home.applications'),
        value: deploymentStats.applicationCount,
        description: t('home.applicationsDesc'),
        path: to('/applications'),
        accent: 'success',
      },
      {
        key: 'todayDeploys',
        label: t('home.todayDeploys'),
        value: deploymentStats.todayDeploys,
        description: t('home.todayDeploysDesc'),
        path: to('/deployments'),
        accent: 'warning',
      },
    ];
  });

  function isAbortError(error: unknown): boolean {
    if (error instanceof DOMException && error.name === 'AbortError') {
      return true;
    }
    if (!error || typeof error !== 'object') {
      return false;
    }
    const code = (error as { code?: unknown }).code;
    return code === 'ERR_CANCELED' || code === 'request_aborted';
  }

  function errorMessage(error: unknown, fallback: string): string {
    return error instanceof Error && error.message ? error.message : fallback;
  }

  function resetOverview() {
    pipelineStats.projectCount = 0;
    pipelineStats.todayRuns = 0;
    deploymentStats.applicationCount = 0;
    deploymentStats.todayDeploys = 0;
    recentRuns.value = [];
    recentDeploys.value = [];
  }

  function cancelOverviewRequests() {
    buildsSeq += 1;
    deploysSeq += 1;
    buildsAbort?.abort();
    buildsAbort = undefined;
    deploysAbort?.abort();
    deploysAbort = undefined;
  }

  async function loadBuilds(projectId: string) {
    const seq = ++buildsSeq;
    buildsAbort?.abort();
    const controller = new AbortController();
    buildsAbort = controller;
    buildsStatus.value = 'loading';
    buildsError.value = '';

    const todayStart = getTodayStart();
    const todayEnd = todayStart.add(1, 'day');

    try {
      const [repositoryRes, pipelineRunsRes, pipelineTodayRunsRes] = await Promise.all([
        repositoryApi.list(projectId, { per_page: 1 }, controller.signal),
        pipelineRunApi.list(projectId, { per_page: 5 }, { signal: controller.signal }),
        pipelineRunApi.list(
          projectId,
          {
            per_page: 1,
            date_from: todayStart.toISOString(),
            date_to: todayEnd.toISOString(),
          },
          { signal: controller.signal }
        ),
      ]);
      if (!active || seq !== buildsSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      pipelineStats.projectCount = repositoryRes.total;
      recentRuns.value = pipelineRunsRes.items;
      pipelineStats.todayRuns = pipelineTodayRunsRes.total;
      buildsStatus.value = 'success';
    } catch (error) {
      if (
        !active ||
        seq !== buildsSeq ||
        projectStore.activeProjectId !== projectId ||
        isAbortError(error)
      ) {
        return;
      }
      buildsStatus.value = 'error';
      buildsError.value = errorMessage(error, t('home.loadFailed'));
    } finally {
      if (buildsAbort === controller) {
        buildsAbort = undefined;
      }
    }
  }

  async function loadDeploys(projectId: string) {
    const seq = ++deploysSeq;
    deploysAbort?.abort();
    const controller = new AbortController();
    deploysAbort = controller;
    deploysStatus.value = 'loading';
    deploysError.value = '';

    const todayStart = getTodayStart();
    const todayEnd = todayStart.add(1, 'day');

    try {
      const [applicationRes, deploymentTodayRes, deploymentRecentRes] = await Promise.all([
        applicationApi.list(projectId, { per_page: 1 }, controller.signal),
        deploymentApi.list(
          projectId,
          {
            per_page: 1,
            date_from: todayStart.toISOString(),
            date_to: todayEnd.toISOString(),
          },
          controller.signal
        ),
        deploymentApi.list(projectId, { per_page: 5 }, controller.signal),
      ]);
      if (!active || seq !== deploysSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      deploymentStats.applicationCount = applicationRes.total;
      deploymentStats.todayDeploys = deploymentTodayRes.total;
      recentDeploys.value = deploymentRecentRes.items;
      deploysStatus.value = 'success';
    } catch (error) {
      if (
        !active ||
        seq !== deploysSeq ||
        projectStore.activeProjectId !== projectId ||
        isAbortError(error)
      ) {
        return;
      }
      deploysStatus.value = 'error';
      deploysError.value = errorMessage(error, t('home.loadFailed'));
    } finally {
      if (deploysAbort === controller) {
        deploysAbort = undefined;
      }
    }
  }

  async function loadProjectOverview(projectId: string | null) {
    loadedProjectId = projectId;
    resetOverview();
    cancelOverviewRequests();
    if (!projectId) {
      buildsStatus.value = 'success';
      buildsError.value = '';
      deploysStatus.value = 'success';
      deploysError.value = '';
      return;
    }
    await Promise.allSettled([loadBuilds(projectId), loadDeploys(projectId)]);
  }

  async function refreshProjectsAndOverview() {
    const seq = ++projectsSeq;
    projectsAbort?.abort();
    const controller = new AbortController();
    projectsAbort = controller;

    resetOverview();
    cancelOverviewRequests();
    buildsStatus.value = 'loading';
    buildsError.value = '';
    deploysStatus.value = 'loading';
    deploysError.value = '';

    try {
      if (authStore.user?.id) {
        await projectStore.ensureProjectsLoaded(authStore.user.id);
      } else {
        await projectStore.fetchProjects(controller.signal);
      }
    } catch (error) {
      if (!active || seq !== projectsSeq || isAbortError(error)) {
        return;
      }
      bootstrapped = true;
      const message = errorMessage(error, t('home.loadFailed'));
      buildsStatus.value = 'error';
      buildsError.value = message;
      deploysStatus.value = 'error';
      deploysError.value = message;
      return;
    } finally {
      if (projectsAbort === controller) {
        projectsAbort = undefined;
      }
    }

    if (!active || seq !== projectsSeq) {
      return;
    }
    bootstrapped = true;
    await loadProjectOverview(projectStore.activeProjectId);
  }

  function openSection(subPath: string) {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, subPath) : '/projects');
  }

  function openRepository(repositoryId?: string) {
    const projectId = projectStore.activeProjectId;
    if (!projectId || !repositoryId) {
      return;
    }
    void router.push(projectPath(projectId, `/repository/${encodeURIComponent(repositoryId)}`));
  }

  function openApplication(applicationId?: string) {
    const projectId = projectStore.activeProjectId;
    if (!projectId || !applicationId) {
      return;
    }
    void router.push(projectPath(projectId, `/application/${encodeURIComponent(applicationId)}`));
  }

  function retryBuilds() {
    const activeProjectId = projectStore.activeProjectId;
    if (!activeProjectId) {
      void refreshProjectsAndOverview();
      return;
    }
    void loadBuilds(activeProjectId);
  }

  function retryDeploys() {
    const activeProjectId = projectStore.activeProjectId;
    if (!activeProjectId) {
      void refreshProjectsAndOverview();
      return;
    }
    void loadDeploys(activeProjectId);
  }

  watch(
    () => projectStore.activeProjectId,
    (nextProjectId) => {
      if (!bootstrapped || nextProjectId === loadedProjectId) {
        return;
      }
      void loadProjectOverview(nextProjectId);
    }
  );

  onMounted(async () => {
    if (!authStore.user) {
      const controller = new AbortController();
      userAbort = controller;
      try {
        await authStore.fetchUser(controller.signal);
      } catch (error) {
        if (!active || isAbortError(error)) {
          return;
        }
        toast.error(errorMessage(error, t('login.fetchUserFailed')));
      } finally {
        if (userAbort === controller) {
          userAbort = undefined;
        }
      }
    }
    if (!active) {
      return;
    }
    await refreshProjectsAndOverview();
  });

  onBeforeUnmount(() => {
    active = false;
    projectsSeq += 1;
    userAbort?.abort();
    userAbort = undefined;
    projectsAbort?.abort();
    projectsAbort = undefined;
    cancelOverviewRequests();
  });
</script>
