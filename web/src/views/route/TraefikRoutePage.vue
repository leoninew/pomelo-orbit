<template>
  <RouteProjectReadinessGate
    :project-id="projectStore.activeProjectId"
    :return-to="currentRoute.fullPath"
    @ready="fetchRoutes"
  >
    <div class="space-y-6">
      <AppToolbar class="app-toolbar-simple" :aria-label="t('traefikRoute.toolbar')">
        <SearchControl
          v-model="searchText"
          :placeholder="t('traefikRoute.searchPlaceholder')"
          :loading="status === 'loading'"
          class="shrink-0"
          @search="handleSearch"
        />
      </AppToolbar>

      <div v-if="status === 'loading'" class="app-list-surface">
        <AppLoadingState />
      </div>
      <div v-else-if="status === 'error'" class="app-list-surface py-16 text-center">
        <p class="text-sm text-destructive">{{ error || t('traefikRoute.toast.loadFailed') }}</p>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('traefikRoute.serviceCheckHint') }}</p>
        <button class="app-link mx-auto mt-3 block" @click="fetchRoutes">
          {{ t('traefikRoute.retry') }}
        </button>
      </div>
      <div v-else class="app-list-surface">
        <AppEmptyState v-if="filteredRoutes.length === 0" />
        <div v-else class="overflow-x-auto">
          <table class="app-data-table table-fixed min-w-[1080px]">
            <colgroup>
              <col class="w-[20%]" />
              <col class="w-[10%]" />
              <col class="w-[9%]" />
              <col class="w-[27%]" />
              <col class="w-[17%]" />
              <col class="w-[9%]" />
              <col class="w-[8%]" />
            </colgroup>
            <thead>
              <tr>
                <th>{{ t('traefikRoute.fields.name') }}</th>
                <th>{{ t('traefikRoute.fields.provider') }}</th>
                <th>{{ t('common.status') }}</th>
                <th>{{ t('traefikRoute.fields.rule') }}</th>
                <th>{{ t('traefikRoute.fields.service') }}</th>
                <th>{{ t('traefikRoute.fields.entrypoints') }}</th>
                <th>{{ t('traefikRoute.fields.protocol') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="traefikRoute in filteredRoutes" :key="traefikRoute.name">
                <td class="max-w-0 text-foreground">
                  <AppTruncatedText :text="traefikRoute.name" />
                </td>
                <td class="whitespace-nowrap text-foreground">{{ traefikRoute.provider }}</td>
                <td>
                  <AppBadge
                    variant="status"
                    :tone="traefikRoute.status === 'enabled' ? 'success' : 'default'"
                  >
                    {{ traefikRoute.status }}
                  </AppBadge>
                </td>
                <td class="max-w-0">
                  <a
                    v-if="
                      !isTCPRouter(traefikRoute) &&
                      buildRouteUrl(traefikRoute.rule, traefikRoute.tls)
                    "
                    :href="buildRouteUrl(traefikRoute.rule, traefikRoute.tls)!"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="app-link inline-flex max-w-full items-center gap-1"
                  >
                    <AppTruncatedText :text="traefikRoute.rule" />
                    <ExternalLink class="size-3 shrink-0" />
                  </a>
                  <AppTruncatedText v-else :text="traefikRoute.rule" class="text-foreground" />
                </td>
                <td class="max-w-0 text-foreground">
                  <AppTruncatedText :text="traefikRoute.service" />
                </td>
                <td class="max-w-0" :title="traefikRoute.entrypoints.join(', ')">
                  <div class="flex flex-nowrap gap-1 overflow-hidden">
                    <AppBadge
                      v-for="entrypoint in traefikRoute.entrypoints"
                      :key="entrypoint"
                      variant="pill"
                    >
                      {{ entrypoint }}
                    </AppBadge>
                  </div>
                </td>
                <td class="whitespace-nowrap">
                  <AppBadge
                    variant="category"
                    :tone="
                      isTCPRouter(traefikRoute) ? 'warning' : traefikRoute.tls ? 'info' : 'default'
                    "
                  >
                    {{ isTCPRouter(traefikRoute) ? 'TCP' : traefikRoute.tls ? 'HTTPS' : 'HTTP' }}
                  </AppBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </RouteProjectReadinessGate>
</template>

<script setup lang="ts">
  import { ExternalLink } from '@lucide/vue';
  import { computed, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute } from 'vue-router';
  import { traefikRouteApi } from '@/api/route/traefik';
  import RouteProjectReadinessGate from '@/components/route/RouteProjectReadinessGate.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import type { TraefikRouterResp } from '@/gen/proto/orbit/v1/route/traefik';
  import { useProjectStore } from '@/stores/project';
  import AppToolbar from '@/components/ui/AppToolbar.vue';

  const { t } = useI18n();
  const currentRoute = useRoute();
  const projectStore = useProjectStore();
  const { status, error, execute } = useAbortableRequest();
  const routes = ref<TraefikRouterResp[]>([]);
  const searchText = ref('');
  const appliedSearch = ref('');

  const filteredRoutes = computed(() => {
    const search = appliedSearch.value.trim().toLowerCase();
    if (!search) {
      return routes.value;
    }
    return routes.value.filter(
      (router) =>
        router.name.toLowerCase().includes(search) ||
        router.rule.toLowerCase().includes(search) ||
        router.service.toLowerCase().includes(search) ||
        router.provider.toLowerCase().includes(search)
    );
  });

  async function fetchRoutes() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    try {
      await execute(async () => {
        const data = await traefikRouteApi.list(projectId);
        if (projectStore.activeProjectId === projectId) {
          routes.value = data.items;
        }
      });
    } catch {
      // The page renders the error state from useAbortableRequest.
    }
  }

  function handleSearch() {
    appliedSearch.value = searchText.value;
  }

  function buildRouteUrl(rule: string, tls: boolean): string | null {
    const match = rule.match(/Host\(`([^`]+)`\)/);
    if (!match) {
      return null;
    }
    return `${tls ? 'https' : 'http'}://${match[1]}`;
  }

  function isTCPRouter(router: TraefikRouterResp): boolean {
    return router.rule.startsWith('HostSNI(');
  }

  watch(
    () => projectStore.activeProjectId,
    () => {
      routes.value = [];
    }
  );
</script>
