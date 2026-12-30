import { computed, onUnmounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import { serviceApi } from '@/api/service/service';
import { useToast } from '@/composables/useToast';
import type { ServiceComponentDetailResp, ServiceResp } from '@/gen/proto/orbit/v1/service/service';
import { projectPath } from '@/router/projectScope';
import { useProjectStore } from '@/stores/project';
import { buildServiceComponentEnvironmentPayload } from './serviceComponentOverlay';
import { useServiceComponentOverlayEditors } from './useServiceComponentOverlayEditors';

export function useServiceComponentDetail() {
  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();
  const editors = useServiceComponentOverlayEditors();

  const loading = ref(false);
  const operating = ref(false);
  let active = true;
  let loadRequestSeq = 0;

  const serviceId = computed(() => String(route.params.id || ''));
  const componentId = computed(() => String(route.params.componentId || ''));

  const service = ref<ServiceResp>();
  const detail = ref<ServiceComponentDetailResp>();
  const breadcrumbs = computed(() => {
    const currentService = service.value;
    const projectId = projectStore.activeProjectId;
    if (!currentService || !detail.value || !projectId) {
      return [];
    }
    return [
      {
        label: currentService.application_name,
        to: projectPath(projectId, `/service/${currentService.id}`),
      },
    ];
  });
  const draft = computed(() => Boolean(detail.value?.version_component));

  function isCurrentTarget(
    targetProjectId: string,
    targetServiceId: string,
    targetComponentId: string
  ): boolean {
    return (
      active &&
      projectStore.activeProjectId === targetProjectId &&
      serviceId.value === targetServiceId &&
      componentId.value === targetComponentId
    );
  }

  async function persistComponentEnvironment() {
    const component = detail.value?.service_component;
    const currentProjectId = projectStore.activeProjectId;
    if (!component || operating.value) {
      return;
    }
    if (!currentProjectId) {
      toast.error(t('common.selectProject'));
      return;
    }
    const currentServiceId = serviceId.value;
    const currentComponentId = componentId.value;
    operating.value = true;
    try {
      const updated = await serviceApi.updateComponent(
        currentProjectId,
        currentServiceId,
        currentComponentId,
        buildServiceComponentEnvironmentPayload(component, editors.environmentRows.value)
      );
      if (!isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)) {
        return;
      }
      if (detail.value) {
        detail.value = { ...detail.value, service_component: updated };
        editors.markEnvironmentSaved();
      }
      toast.success(t('environment.saved'));
    } catch (error) {
      if (!isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('environment.saveFailed'));
    } finally {
      if (active) {
        operating.value = false;
      }
    }
  }

  async function load() {
    const requestSeq = ++loadRequestSeq;
    const currentServiceId = serviceId.value;
    const currentComponentId = componentId.value;
    const currentProjectId = projectStore.activeProjectId;
    if (!currentServiceId || !currentComponentId) {
      service.value = undefined;
      detail.value = undefined;
      loading.value = false;
      return;
    }
    if (!currentProjectId) {
      service.value = undefined;
      detail.value = undefined;
      loading.value = false;
      toast.error(t('common.selectProject'));
      await router.push('/projects');
      return;
    }
    loading.value = true;
    try {
      const [serviceValue, value] = await Promise.all([
        serviceApi.get(currentProjectId, currentServiceId),
        serviceApi.getComponent(currentProjectId, currentServiceId, currentComponentId),
      ]);
      if (
        requestSeq !== loadRequestSeq ||
        !isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)
      ) {
        return;
      }
      service.value = serviceValue;
      detail.value = value;
      editors.applyDraft(value);
    } catch (error) {
      if (
        requestSeq !== loadRequestSeq ||
        !isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)
      ) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('service.componentDetail.loadFailed'));
      await router.push(projectPath(currentProjectId, `/service/${currentServiceId}`));
    } finally {
      if (active && requestSeq === loadRequestSeq) {
        loading.value = false;
      }
    }
  }

  function goBack() {
    const projectId = projectStore.activeProjectId;
    void router.push(
      projectId ? projectPath(projectId, `/service/${serviceId.value}`) : '/projects'
    );
  }

  async function save() {
    if (operating.value || !detail.value) {
      return;
    }
    const payload = editors.prepareSavePayload();
    if (!payload) {
      return;
    }
    const currentProjectId = projectStore.activeProjectId;
    if (!currentProjectId) {
      toast.error(t('common.selectProject'));
      return;
    }
    const currentServiceId = serviceId.value;
    const currentComponentId = componentId.value;
    operating.value = true;
    try {
      const updated = await serviceApi.updateComponent(
        currentProjectId,
        currentServiceId,
        currentComponentId,
        payload
      );
      if (!isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)) {
        return;
      }
      if (detail.value) {
        const nextDetail: ServiceComponentDetailResp = {
          ...detail.value,
          service_component: updated,
        };
        detail.value = nextDetail;
        editors.applyDraft(nextDetail);
      }
      toast.success(t('service.componentDetail.savedPendingDeploy'));
    } catch (error) {
      if (!isCurrentTarget(currentProjectId, currentServiceId, currentComponentId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('service.componentDetail.saveFailed'));
    } finally {
      if (active) {
        operating.value = false;
      }
    }
  }

  watch(
    () => [serviceId.value, componentId.value, projectStore.activeProjectId] as const,
    () => {
      editors.resetEditingState();
      void load();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
  });

  return {
    loading,
    operating,
    detail,
    breadcrumbs,
    draft,
    ...editors,
    persistComponentEnvironment,
    goBack,
    save,
  };
}
