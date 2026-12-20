<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="gateway?.name || t('gateway.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="gateway"
          class="app-button-primary"
          :disabled="operating"
          @click="openDeployDialog"
        >
          <Rocket class="size-4" />
          {{ t('gateway.actions.deploy') }}
        </button>
        <button
          v-if="gateway"
          class="app-button"
          :disabled="!gatewayRuntimeLogTarget"
          @click="openGatewayLogs"
        >
          <ScrollText class="size-4" />
          {{ t('gateway.actions.logs') }}
        </button>
        <button
          v-if="gateway"
          class="app-button-danger"
          :disabled="operating || !canStop"
          @click="openStopDialog"
        >
          <Square class="size-4" />
          {{ t('gateway.actions.stop') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loadStatus === 'loading'" size="section" />

    <p v-else-if="loadStatus === 'error'" class="py-12 text-center text-sm text-destructive">
      {{ t('gateway.toast.loadDetailFailed') }}
    </p>

    <template v-else-if="gateway">
      <DetailInfoCard
        :title="t('gateway.sections.basicInfo')"
        editable
        :disabled="operating"
        @edit="openEditSection('basicInfo')"
      >
        <template #actions>
          <button class="app-button" @click="goWorkload">
            <Layers class="size-4" />
            {{ t('gateway.openWorkload') }}
          </button>
        </template>
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('gateway.fields.name') }}</dt>
            <dd>{{ gateway.name }}</dd>
          </div>
          <div>
            <dt>{{ t('gateway.fields.code') }}</dt>
            <dd>{{ gateway.code }}</dd>
          </div>
          <div>
            <dt>{{ t('gateway.fields.internalDomain') }}</dt>
            <dd>{{ gateway.internal_domain }}</dd>
          </div>
          <div>
            <dt>{{ t('gateway.fields.externalDomain') }}</dt>
            <dd>{{ gateway.external_domain || '-' }}</dd>
          </div>
          <div>
            <dt>{{ t('common.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(gateway.created_at) }}</dd>
          </div>
          <div>
            <dt>{{ t('common.updatedAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(gateway.updated_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard
        :title="t('gateway.sections.traefikApi')"
        editable
        :disabled="operating"
        @edit="openEditSection('traefikApi')"
      >
        <dl class="app-detail-info-grid">
          <div class="flex min-w-0 flex-wrap gap-x-2 gap-y-1">
            <dt>{{ t('gateway.fields.restApiUrl') }}</dt>
            <dd class="break-all">
              <a
                :href="gateway.rest_api_url"
                target="_blank"
                rel="noopener noreferrer"
                class="app-link inline-flex max-w-full items-center gap-1"
              >
                <span class="min-w-0 break-all">{{ gateway.rest_api_url }}</span>
                <ExternalLink class="size-3.5 shrink-0" />
              </a>
            </dd>
          </div>
          <div class="flex min-w-0 flex-wrap gap-x-2 gap-y-1">
            <dt>{{ t('gateway.fields.restApiHostUrl') }}</dt>
            <dd class="break-all">{{ gateway.rest_api_host_url }}</dd>
          </div>
          <div>
            <dt>{{ t('gateway.fields.restReadyTimeout') }}</dt>
            <dd>{{ gateway.rest_ready_timeout_seconds }}s</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard
        :title="t('gateway.sections.ingressDefaults')"
        editable
        :disabled="operating"
        @edit="openEditSection('ingressDefaults')"
      >
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('gateway.fields.defaultEntrypoint') }}</dt>
            <dd>
              <AppBadge variant="pill">{{ gateway.default_entrypoint }}</AppBadge>
            </dd>
          </div>
          <div>
            <dt>{{ t('gateway.fields.tlsMode') }}</dt>
            <dd>
              <AppBadge variant="pill">{{ gateway.tls_mode }}</AppBadge>
            </dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard
        :title="t('gateway.sections.routeCertificates')"
        editable
        :disabled="operating"
        @edit="openEditSection('routeCertificates')"
      >
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('gateway.fields.acmeProfile') }}</dt>
            <dd>
              <AppBadge variant="pill">{{ t(acmeProfileLabelKey(gateway.acme_profile)) }}</AppBadge>
            </dd>
          </div>
          <div v-if="gateway.acme_profile">
            <dt>{{ t('gateway.fields.acmeEmail') }}</dt>
            <dd>{{ gateway.acme_email }}</dd>
          </div>
          <div v-if="usesDNSProfile(gateway.acme_profile)">
            <dt>{{ t('gateway.fields.dnsApiToken') }}</dt>
            <dd>
              <AppBadge :tone="gateway.has_dns_api_token ? 'success' : 'default'" variant="pill">
                {{
                  gateway.has_dns_api_token
                    ? t('gateway.dnsApiTokenStatus.configured')
                    : t('gateway.dnsApiTokenStatus.notConfigured')
                }}
              </AppBadge>
            </dd>
          </div>
        </dl>
      </DetailInfoCard>
    </template>

    <div v-else class="app-list-surface">
      <AppEmptyState />
    </div>

    <GatewayConfigEditDialogs
      v-model:section="editingSection"
      :gateway="gateway"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="configBusy = $event"
      @saved="gateway = $event"
    />

    <GatewayOperationDialogs
      ref="operationDialogs"
      :gateway="gateway"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="operationBusy = $event"
      @deployed="runtimeLogTarget = $event"
      @stopped="loadGateway"
    />

    <RuntimeContainerLogsDrawer
      v-if="runtimeLogTarget"
      v-model:open="isGatewayLogsDrawerOpen"
      :target="runtimeLogTarget"
    />
  </div>
</template>

<script setup lang="ts">
  import { ExternalLink, Layers, Rocket, ScrollText, Square } from '@lucide/vue';
  import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { gatewayApi } from '@/api/gateway/gateway';
  import GatewayConfigEditDialogs from '@/components/gateway/GatewayConfigEditDialogs.vue';
  import GatewayOperationDialogs from '@/components/gateway/GatewayOperationDialogs.vue';
  import {
    acmeProfileLabelKey,
    usesDNSProfile,
    type GatewayConfigSection,
  } from '@/components/gateway/gatewayConfigForm';
  import RuntimeContainerLogsDrawer from '@/components/service/RuntimeContainerLogsDrawer.vue';
  import type { RuntimeContainerLogTarget } from '@/components/service/runtimeContainerLogs';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { provideLogStreamCache } from '@/composables/useLogStream';
  import type { AsyncStatus } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import { MANAGED_GATEWAY_COMPONENT_NAME } from '@/constants/gateway';
  import type { GatewayResp } from '@/gen/proto/orbit/v1/gateway/gateway';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';

  const toast = useToast();
  const { t } = useI18n();
  const router = useRouter();
  const projectStore = useProjectStore();
  provideLogStreamCache(() => projectStore.activeProjectId ?? '');

  const gateway = ref<GatewayResp | null>(null);
  const loadStatus = ref<AsyncStatus>('idle');
  let loadRequestSeq = 0;

  const editingSection = ref<GatewayConfigSection | null>(null);
  const configBusy = ref(false);
  const operationBusy = ref(false);
  const operating = computed(() => configBusy.value || operationBusy.value);
  const operationDialogs = ref<InstanceType<typeof GatewayOperationDialogs>>();

  const runtimeLogTarget = ref<RuntimeContainerLogTarget>();
  const isGatewayLogsDrawerOpen = computed({
    get: () => runtimeLogTarget.value !== undefined,
    set: (open) => {
      if (!open) {
        runtimeLogTarget.value = undefined;
      }
    },
  });

  const gatewayRuntimeLogTarget = computed<RuntimeContainerLogTarget | undefined>(() => {
    const current = gateway.value;
    if (!current || !current.service_id) {
      return undefined;
    }
    return {
      applicationId: current.id,
      serviceId: current.service_id,
      component: MANAGED_GATEWAY_COMPONENT_NAME,
      title: t('gateway.actions.logs'),
    };
  });

  const canStop = computed(() => Boolean(gateway.value?.service_id));

  function openEditSection(section: GatewayConfigSection) {
    if (!gateway.value || operating.value) {
      return;
    }
    editingSection.value = section;
  }

  function openDeployDialog() {
    void operationDialogs.value?.openDeploy();
  }

  function openStopDialog() {
    operationDialogs.value?.openStop();
  }

  function openGatewayLogs() {
    runtimeLogTarget.value = gatewayRuntimeLogTarget.value;
  }

  function goWorkload() {
    if (!gateway.value || !projectStore.activeProjectId) {
      return;
    }
    void router.push(projectPath(projectStore.activeProjectId, `/application/${gateway.value.id}`));
  }

  async function loadGateway() {
    const requestSeq = ++loadRequestSeq;
    const projectId = projectStore.activeProjectId;
    gateway.value = null;
    if (!projectId) {
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    try {
      const response = await gatewayApi.list(projectId);
      if (requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      gateway.value = response.items[0] ?? null;
      loadStatus.value = 'loaded';
    } catch {
      if (requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      loadStatus.value = 'error';
      toast.error(t('gateway.toast.loadDetailFailed'));
    }
  }

  watch(
    () => projectStore.activeProjectId,
    () => {
      editingSection.value = null;
      runtimeLogTarget.value = undefined;
      void loadGateway();
    }
  );

  onMounted(() => {
    void loadGateway();
  });

  onUnmounted(() => {
    loadRequestSeq += 1;
  });
</script>
