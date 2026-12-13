<template>
  <div class="flex flex-col gap-4">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="routeData?.name ?? t('route.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="routeData && !routeData.enabled"
          type="button"
          class="app-button-primary h-9 px-3"
          :disabled="operating || isSyncDialogOpen"
          @click="handleSetEnabled(true)"
        >
          <Play class="size-4" />
          {{ t('route.status.enabled') }}
        </button>
        <button
          v-else-if="routeData"
          type="button"
          class="app-button-warning h-9 px-3"
          :disabled="operating || isSyncDialogOpen"
          @click="handleSetEnabled(false)"
        >
          <PowerOff class="size-4" />
          {{ t('route.status.disabled') }}
        </button>
        <button
          v-if="routeData"
          type="button"
          class="h-9 px-3"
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
          class="app-button h-9 px-3"
          :disabled="operating"
          @click="openGatewayLogs"
        >
          <ScrollText class="size-4" />
          {{ t('route.actions.logs') }}
        </button>
        <button
          v-if="routeData"
          type="button"
          class="app-button-danger h-9 px-3"
          :disabled="operating"
          @click="openDeleteModal"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button h-9 px-4" @click="goToRoutes">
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
          <div class="flex gap-2">
            <dt>{{ t('route.fields.name') }}</dt>
            <dd class="text-foreground">{{ routeData.name }}</dd>
          </div>
          <div class="flex gap-2">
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
          <div v-if="routeData.protocol === 'http'" class="flex gap-2">
            <dt>{{ t('route.fields.pathPrefix') }}</dt>
            <dd class="text-foreground">{{ routeData.path_prefix }}</dd>
          </div>
          <div v-if="routeData.protocol === 'tcp'" class="flex gap-2">
            <dt>{{ t('route.fields.listenPort') }}</dt>
            <dd class="text-foreground">{{ routeData.listen_port }}</dd>
          </div>
          <div class="flex min-w-0 gap-2">
            <dt>{{ t('route.fields.targetService') }}</dt>
            <dd class="min-w-0"><RouteTargetServiceLink :route="routeData" /></dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('route.fields.targetAddress') }}</dt>
            <dd class="text-foreground">{{ routeTargetAddress(routeData) }}</dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('common.status') }}</dt>
            <dd>
              <AppBadge variant="status" :tone="routeData.enabled ? 'success' : 'default'">
                <CircleMinus v-if="!routeData.enabled" class="size-4 shrink-0" aria-hidden="true" />
                {{ routeData.enabled ? t('route.status.enabled') : t('route.status.disabled') }}
              </AppBadge>
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('route.fields.syncStatus') }}</dt>
            <dd>
              <AppBadge variant="status" :tone="routeSyncStatusTone(routeData.sync_status)">
                {{ t(routeSyncStatusKey(routeData.sync_status)) }}
              </AppBadge>
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('route.fields.syncedAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(routeData.synced_at) }}</dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('route.fields.protocol') }}</dt>
            <dd class="text-sm text-foreground">{{ routeData.protocol.toUpperCase() }}</dd>
          </div>
          <div class="flex gap-2">
            <dt>{{ t('common.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(routeData.created_at) }}</dd>
          </div>
          <div class="flex gap-2">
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
              class="app-button h-9 px-3"
              :disabled="operating || isSyncDialogOpen || isEditDialogOpen"
              @click="openEditModal"
            >
              <ShieldCheck class="size-4" />
              {{ t('route.configureCertificate') }}
            </button>
          </div>

          <div
            v-if="routeData.cert_summary"
            class="space-y-2 rounded-md border border-border bg-muted/40 p-4 text-sm"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="font-medium text-foreground">{{ t('route.certSummary.title') }}</span>
              <div class="flex flex-wrap items-center gap-2">
                <AppBadge v-if="routeData.cert_summary.expired" variant="default" tone="error">
                  {{ t('route.certSummary.expired') }}
                </AppBadge>
                <AppBadge
                  v-if="!routeData.cert_summary.matches_domain"
                  variant="default"
                  tone="warning"
                >
                  {{ t('route.certSummary.domainMismatch') }}
                </AppBadge>
              </div>
            </div>
            <dl class="app-detail-info-grid">
              <div class="flex gap-2">
                <dt>{{ t('route.certSummary.dnsNames') }}</dt>
                <dd class="break-all text-foreground">
                  {{ routeData.cert_summary.dns_names.join(', ') || '-' }}
                </dd>
              </div>
              <div class="flex gap-2">
                <dt>{{ t('route.certSummary.notAfter') }}</dt>
                <dd class="tabular-nums text-foreground">
                  {{ formatTime(routeData.cert_summary.not_after) }}
                </dd>
              </div>
              <div v-if="routeData.cert_summary.issuer" class="flex gap-2">
                <dt>{{ t('route.certSummary.issuer') }}</dt>
                <dd class="break-words text-muted-foreground">
                  {{ routeData.cert_summary.issuer }}
                </dd>
              </div>
            </dl>
          </div>
        </div>
      </DetailInfoCard>
    </template>

    <RouteFormDialog v-model:open="isEditDialogOpen" :route="routeData" @saved="handleFormSaved" />

    <AppDialog
      v-model:open="isDeleteDialogOpen"
      :title="t('route.deleteRoute')"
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
    CircleMinus,
    ExternalLink,
    Play,
    PowerOff,
    RefreshCw,
    ScrollText,
    ShieldCheck,
    ShieldOff,
    Trash2,
  } from '@lucide/vue';
  import { computed, onMounted, ref } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { gatewayApi } from '@/api/gateway/gateway';
  import { routeApi } from '@/api/route/route';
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
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import { MANAGED_GATEWAY_COMPONENT_NAME } from '@/constants/gateway';
  import type { GatewayResp } from '@/gen/proto/orbit/v1/gateway/gateway';
  import type { RouteResp } from '@/gen/proto/orbit/v1/route/route';
  import { useProjectStore } from '@/stores/project';
  import { formatTime } from '@/utils/time';

  const currentRoute = useRoute();
  const router = useRouter();
  const routeId = currentRoute.params.id as string;
  const toast = useToast();
  const projectStore = useProjectStore();
  provideLogStreamCache(() => `${projectStore.activeProjectId}:${routeId}`);
  const { t } = useI18n();

  const { loading: basicInfoLoading, execute } = useStatusAsync();
  const { loading: operating, execute: executeOp } = useStatusAsync();

  const routeData = ref<RouteResp>();
  const isEditDialogOpen = ref(false);
  const isDeleteDialogOpen = ref(false);
  const isSyncDialogOpen = ref(false);
  const deleteSubmitError = ref('');
  const gatewayForLogs = ref<GatewayResp>();
  const isGatewayLogsDrawerOpen = ref(false);

  function selectedProjectId() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      throw new Error(t('route.toast.selectProjectRequired'));
    }
    return projectId;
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
    try {
      await execute(async () => {
        const data = await routeApi.get(selectedProjectId(), routeId);
        routeData.value = data;
        if (refreshGateway) {
          await loadGatewayForLogs(data.gateway_application_id);
        }
      });
    } catch {
      toast.error(t('route.toast.loadDetailFailed'));
      void router.push('/routes');
    }
  }

  async function loadGatewayForLogs(applicationId: string) {
    gatewayForLogs.value = undefined;
    if (!applicationId) {
      return;
    }
    try {
      gatewayForLogs.value = await gatewayApi.get(selectedProjectId(), applicationId);
    } catch {
      // Route detail remains available when its Gateway runtime is unavailable.
    }
  }

  function openEditModal() {
    if (!routeData.value) {
      return;
    }
    isEditDialogOpen.value = true;
  }

  function openDeleteModal() {
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  async function handleSetEnabled(enabled: boolean) {
    try {
      await executeOp(async () => {
        const projectId = selectedProjectId();
        if (enabled) {
          await routeApi.enable(projectId, routeId);
          toast.success(t('route.toast.enableSuccess'));
        } else {
          await routeApi.disable(projectId, routeId);
          toast.success(t('route.toast.disableSuccess'));
        }
        await fetchRoute(false);
      });
    } catch (error) {
      toast.error(
        error instanceof Error
          ? error.message
          : t(enabled ? 'route.toast.enableFailed' : 'route.toast.disableFailed')
      );
    }
  }

  async function handleDelete() {
    deleteSubmitError.value = '';
    try {
      await executeOp(async () => {
        await routeApi.delete(selectedProjectId(), routeId);
        toast.success(t('route.toast.deleteSuccess'));
        void router.push('/routes');
      });
    } catch (error) {
      deleteSubmitError.value =
        error instanceof Error ? error.message : t('route.toast.deleteFailed');
    }
  }

  function openSyncModal() {
    isSyncDialogOpen.value = true;
  }

  function goToRoutes() {
    void router.push('/routes');
  }

  async function handleFormSaved(updated: RouteResp, action: 'save' | 'saveAndSync') {
    routeData.value = updated;
    await fetchRoute(false);
    if (action === 'saveAndSync') {
      isSyncDialogOpen.value = true;
    }
  }

  async function handleSyncFinished() {
    await fetchRoute(false);
  }

  async function openGatewayLogs() {
    if (!gatewayRuntimeLogTarget.value) {
      return;
    }
    isGatewayLogsDrawerOpen.value = true;
  }

  onMounted(fetchRoute);
</script>
