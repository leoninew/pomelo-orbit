<template>
  <div class="flex flex-col gap-4">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="routeData?.name ?? t('route.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="routeData && !routeData.enabled"
          type="button"
          class="app-button-primary"
          :disabled="operating || isSyncDialogOpen"
          @click="handleSetEnabled(true)"
        >
          <Play class="size-4" />
          {{ t('route.status.enabled') }}
        </button>
        <button
          v-else-if="routeData"
          type="button"
          class="app-button-warning"
          :disabled="operating || isSyncDialogOpen"
          @click="handleSetEnabled(false)"
        >
          <PowerOff class="size-4" />
          {{ t('route.status.disabled') }}
        </button>
        <button
          v-if="routeData"
          type="button"
          :class="routeData.sync_status !== 'synced' ? 'app-button-warning' : 'app-button'"
          :disabled="operating || isSyncDialogOpen"
          @click="openSyncModal"
        >
          <RefreshCw class="size-4" />
          {{ t('route.actions.sync') }}
        </button>
        <button
          v-if="gatewayRuntimeLogTarget"
          type="button"
          class="app-button"
          :disabled="operating"
          @click="openGatewayLogs"
        >
          <ScrollText class="size-4" />
          {{ t('route.actions.logs') }}
        </button>
        <button
          v-if="routeData"
          type="button"
          class="app-button-danger"
          :disabled="operating"
          @click="openDeleteModal"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button" @click="goToRoutes">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <!-- Loading State -->
    <AppLoadingState v-if="basicInfoLoading" size="section" />

    <!-- Content -->
    <template v-else-if="routeData">
      <!-- Basic Info Card -->
      <DetailInfoCard
        :title="t('route.basicInfo')"
        :editable="Boolean(routeData)"
        :disabled="operating"
        @edit="openEditModal"
      >
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('route.fields.name') }}</dt>
            <dd>{{ routeData.name }}</dd>
          </div>
          <div>
            <dt>{{ t('route.fields.domain') }}</dt>
            <dd>
              <a
                v-if="routeData.enabled && routeData.protocol === 'http'"
                :href="`${routeData.https_enabled ? 'https' : 'http'}://${routeData.domain}`"
                target="_blank"
                rel="noopener noreferrer"
                class="app-link inline-flex items-center gap-1"
              >
                {{ routeData.domain }}
                <ExternalLink class="size-3" />
              </a>
              <span v-else class="text-foreground">{{ routeData.domain }}</span>
            </dd>
          </div>
          <div v-if="routeData.protocol === 'http'">
            <dt>{{ t('route.fields.pathPrefix') }}</dt>
            <dd>{{ routeData.path_prefix }}</dd>
          </div>
          <div v-if="routeData.protocol === 'http'">
            <dt>{{ t('route.fields.stripPrefix') }}</dt>
            <dd>
              <AppBadge variant="status" :tone="routeData.strip_prefix ? 'info' : 'default'">
                {{
                  routeData.strip_prefix
                    ? t('route.stripPrefixState.enabled')
                    : t('route.stripPrefixState.disabled')
                }}
              </AppBadge>
            </dd>
          </div>
          <div v-if="routeData.protocol === 'tcp'">
            <dt>{{ t('route.fields.listenPort') }}</dt>
            <dd>{{ routeData.listen_port }}</dd>
          </div>
          <div class="min-w-0">
            <dt>{{ t('route.fields.targetService') }}</dt>
            <dd>
              <RouteTargetServiceLink
                v-if="projectStore.activeProjectId"
                :project-id="projectStore.activeProjectId"
                :route="routeData"
              />
            </dd>
          </div>
          <div>
            <dt>{{ t('route.fields.targetAddress') }}</dt>
            <dd>{{ routeTargetAddress(routeData) }}</dd>
          </div>
          <div>
            <dt>{{ t('common.status') }}</dt>
            <dd>
              <AppBadge variant="status" :tone="routeData.enabled ? 'success' : 'default'">
                {{ routeData.enabled ? t('route.status.enabled') : t('route.status.disabled') }}
              </AppBadge>
            </dd>
          </div>
          <div>
            <dt>{{ t('route.fields.syncStatus') }}</dt>
            <dd>
              <AppBadge variant="status" :tone="routeSyncStatusTone(routeData.sync_status)">
                {{ t(routeSyncStatusKey(routeData.sync_status)) }}
              </AppBadge>
            </dd>
          </div>
          <div>
            <dt>{{ t('route.fields.syncedAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(routeData.synced_at) }}</dd>
          </div>
          <div>
            <dt>{{ t('route.fields.protocol') }}</dt>
            <dd>{{ routeData.protocol.toUpperCase() }}</dd>
          </div>
          <div>
            <dt>{{ t('common.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(routeData.created_at) }}</dd>
          </div>
          <div>
            <dt>{{ t('common.updatedAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(routeData.updated_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard v-if="routeData.protocol === 'http'" :title="t('route.httpsConfig')">
        <div class="space-y-4 pt-4">
          <div class="flex flex-wrap items-center justify-between gap-4">
            <div class="flex items-center gap-3">
              <ShieldCheck v-if="routeData.https_enabled" class="size-5 text-primary" />
              <ShieldOff v-else class="size-5 text-muted-foreground" />
              <div>
                <p class="text-sm font-medium text-foreground">{{ t('route.savedConfig') }}</p>
                <p class="text-sm text-muted-foreground">{{ savedCertificateLabel }}</p>
              </div>
            </div>
            <button
              type="button"
              class="app-button"
              :disabled="operating || isSyncDialogOpen || isEditDialogOpen"
              @click="openEditModal"
            >
              <ShieldCheck class="size-4" />
              {{ t('route.configureCertificate') }}
            </button>
          </div>

          <RouteCertificateSummaryCard
            v-if="routeData.cert_summary"
            :summary="routeData.cert_summary"
            show-issuer
          />
        </div>
      </DetailInfoCard>
    </template>

    <RouteFormDialog v-model:open="isEditDialogOpen" :route="routeData" @saved="handleFormSaved" />

    <AppDialog
      v-model:open="isDeleteDialogOpen"
      :title="t('route.deleteRoute')"
      :busy="operating"
      width-class="w-[min(420px,calc(100vw-32px))]"
    >
      <p class="text-sm text-foreground">
        {{ t('route.deleteConfirm', { domain: routeData?.domain }) }}
      </p>
      <p v-if="deleteSubmitError" class="app-field-error mt-3" role="alert">
        {{ deleteSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          variant="destructive"
          @cancel="isDeleteDialogOpen = false"
          @confirm="handleDelete"
        />
      </template>
    </AppDialog>

    <RuntimeContainerLogsDrawer
      v-if="gatewayRuntimeLogTarget"
      v-model:open="isGatewayLogsDrawerOpen"
      :target="gatewayRuntimeLogTarget"
    />

    <RouteSyncDialog
      v-model:open="isSyncDialogOpen"
      :route-id="routeData?.id"
      @finished="handleSyncFinished"
    />
  </div>
</template>

<script setup lang="ts">
  import {
    ArrowLeft,
    ExternalLink,
    Play,
    PowerOff,
    RefreshCw,
    ScrollText,
    ShieldCheck,
    ShieldOff,
    Trash2,
  } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { gatewayApi } from '@/api/gateway/gateway';
  import { routeApi } from '@/api/route/route';
  import RouteCertificateSummaryCard from '@/components/route/RouteCertificateSummaryCard.vue';
  import RouteFormDialog from '@/components/route/RouteFormDialog.vue';
  import RouteSyncDialog from '@/components/route/RouteSyncDialog.vue';
  import RouteTargetServiceLink from '@/components/route/RouteTargetServiceLink.vue';
  import {
    routeCertificateLabel,
    routeSyncStatusKey,
    routeSyncStatusTone,
  } from '@/components/route/routeForm';
  import { routeTargetAddress } from '@/components/route/routeTarget';
  import RuntimeContainerLogsDrawer from '@/components/service/RuntimeContainerLogsDrawer.vue';
  import type { RuntimeContainerLogTarget } from '@/components/service/runtimeContainerLogs';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { provideLogStreamCache } from '@/composables/useLogStream';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import { MANAGED_GATEWAY_COMPONENT_NAME } from '@/constants/gateway';
  import type { GatewayResp } from '@/gen/proto/orbit/v1/gateway/gateway';
  import type { RouteResp } from '@/gen/proto/orbit/v1/route/route';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';

  const currentRoute = useRoute();
  const router = useRouter();
  const routeId = computed(() => String(currentRoute.params.id ?? ''));
  const toast = useToast();
  const projectStore = useProjectStore();
  provideLogStreamCache(() => `${projectStore.activeProjectId ?? ''}:${routeId.value}`);
  const { t } = useI18n();

  const { loading: basicInfoLoading, execute } = useAbortableRequest();
  const { loading: operating, execute: executeOp } = useAbortableRequest();

  const routeData = ref<RouteResp>();
  const isEditDialogOpen = ref(false);
  const isDeleteDialogOpen = ref(false);
  const isSyncDialogOpen = ref(false);
  const deleteSubmitError = ref('');
  const gatewayForLogs = ref<GatewayResp>();
  const isGatewayLogsDrawerOpen = ref(false);

  let active = true;
  let loadRequestSeq = 0;

  function isCurrentContext(projectId: string, targetRouteId: string) {
    return active && projectStore.activeProjectId === projectId && routeId.value === targetRouteId;
  }

  function closeOverlays() {
    isEditDialogOpen.value = false;
    isDeleteDialogOpen.value = false;
    isSyncDialogOpen.value = false;
    isGatewayLogsDrawerOpen.value = false;
    deleteSubmitError.value = '';
  }

  const savedCertificateLabel = computed(() =>
    routeData.value ? routeCertificateLabel(routeData.value) : 'HTTP'
  );

  const gatewayRuntimeLogTarget = computed<RuntimeContainerLogTarget | undefined>(() => {
    const current = gatewayForLogs.value;
    if (!current || !current.service_id) {
      return undefined;
    }
    return {
      applicationId: current.id,
      serviceId: current.service_id,
      component: MANAGED_GATEWAY_COMPONENT_NAME,
      title: t('route.actions.logs'),
    };
  });

  async function fetchRoute(refreshGateway = true) {
    const requestSeq = ++loadRequestSeq;
    const projectId = projectStore.activeProjectId;
    const targetRouteId = routeId.value;
    if (!projectId || !targetRouteId) {
      routeData.value = undefined;
      gatewayForLogs.value = undefined;
      return;
    }
    try {
      await execute(async () => {
        const data = await routeApi.get(projectId, targetRouteId);
        if (!isCurrentContext(projectId, targetRouteId) || requestSeq !== loadRequestSeq) {
          return;
        }
        routeData.value = data;
        if (refreshGateway) {
          await loadGatewayForLogs(
            projectId,
            targetRouteId,
            requestSeq,
            data.gateway_application_id
          );
        }
      });
    } catch {
      if (!isCurrentContext(projectId, targetRouteId) || requestSeq !== loadRequestSeq) {
        return;
      }
      toast.error(t('route.toast.loadDetailFailed'));
      await router.push(projectPath(projectId, '/routes'));
    }
  }

  async function loadGatewayForLogs(
    projectId: string,
    targetRouteId: string,
    requestSeq: number,
    applicationId: string
  ) {
    gatewayForLogs.value = undefined;
    if (!applicationId) {
      return;
    }
    try {
      const gateway = await gatewayApi.get(projectId, applicationId);
      if (!isCurrentContext(projectId, targetRouteId) || requestSeq !== loadRequestSeq) {
        return;
      }
      gatewayForLogs.value = gateway;
    } catch {
      // Route detail remains available when its Gateway runtime is unavailable.
    }
  }

  function openEditModal() {
    if (!routeData.value || operating.value) {
      return;
    }
    isEditDialogOpen.value = true;
  }

  function openDeleteModal() {
    if (!routeData.value || operating.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  async function handleSetEnabled(enabled: boolean) {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const targetRouteId = routeId.value;
    if (!projectId || !targetRouteId) {
      return;
    }
    try {
      await executeOp(async () => {
        if (enabled) {
          await routeApi.enable(projectId, targetRouteId);
        } else {
          await routeApi.disable(projectId, targetRouteId);
        }
        if (!isCurrentContext(projectId, targetRouteId)) {
          return;
        }
        toast.success(t(enabled ? 'route.toast.enableSuccess' : 'route.toast.disableSuccess'));
        await fetchRoute(false);
      });
    } catch (error) {
      if (!isCurrentContext(projectId, targetRouteId)) {
        return;
      }
      toast.error(
        error instanceof Error
          ? error.message
          : t(enabled ? 'route.toast.enableFailed' : 'route.toast.disableFailed')
      );
    }
  }

  async function handleDelete() {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const targetRouteId = routeId.value;
    if (!projectId || !targetRouteId) {
      return;
    }
    deleteSubmitError.value = '';
    try {
      await executeOp(async () => {
        await routeApi.delete(projectId, targetRouteId);
        if (!isCurrentContext(projectId, targetRouteId)) {
          return;
        }
        isDeleteDialogOpen.value = false;
        toast.success(t('route.toast.deleteSuccess'));
        await router.push(projectPath(projectId, '/routes'));
      });
    } catch (error) {
      if (!isCurrentContext(projectId, targetRouteId)) {
        return;
      }
      deleteSubmitError.value =
        error instanceof Error ? error.message : t('route.toast.deleteFailed');
    }
  }

  function openSyncModal() {
    if (operating.value) {
      return;
    }
    isSyncDialogOpen.value = true;
  }

  function goToRoutes() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/routes') : '/projects');
  }

  function handleFormSaved(updated: RouteResp, action: 'save' | 'saveAndSync') {
    routeData.value = updated;
    if (action === 'saveAndSync') {
      isSyncDialogOpen.value = true;
    }
  }

  async function handleSyncFinished() {
    await fetchRoute(false);
  }

  async function openGatewayLogs() {
    if (!gatewayRuntimeLogTarget.value || operating.value) {
      return;
    }
    isGatewayLogsDrawerOpen.value = true;
  }

  watch(
    () => [routeId.value, projectStore.activeProjectId] as const,
    () => {
      closeOverlays();
      routeData.value = undefined;
      gatewayForLogs.value = undefined;
      void fetchRoute();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
  });
</script>
