<template>
  <div class="space-y-6">
    <h1 class="app-detail-page-title">
      {{ t('nav.versions') }}
    </h1>
    <AppToolbar class="app-toolbar-scroll" :aria-label="t('application.toolbar')">
      <div class="app-toolbar-row">
        <ComboboxSelect
          :model-value="applicationId"
          :options="applicationOptions"
          :placeholder="t('deployment.filterApplication')"
          width-class="app-toolbar-select"
          :disabled="loadingApplications"
          @update:model-value="handleApplicationChange"
        />
      </div>
    </AppToolbar>

    <div v-if="loadingApplications" class="app-list-surface">
      <AppLoadingState />
    </div>
    <div v-else-if="loadError" class="app-list-surface">
      <div class="py-16 text-center text-destructive">
        <p class="text-sm">{{ loadError }}</p>
      </div>
    </div>
    <AppEmptyState v-else-if="applications.length === 0" />
    <ApplicationDetail
      v-else-if="applicationId"
      :key="applicationId"
      :application-id="applicationId"
      versions-only
    />
  </div>
</template>

<script setup lang="ts">
  import AppToolbar from '@/components/ui/AppToolbar.vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { applicationApi } from '@/api/application/application';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import ComboboxSelect, { type ComboboxOptionValue } from '@/components/ui/ComboboxSelect.vue';
  import { useToast } from '@/composables/useToast';
  import { applicationVersionsApplicationIdKey } from '@/constants/application';
  import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { useStorageStore } from '@/stores/storage';
  import ApplicationDetail from './ApplicationDetail.vue';

  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();
  const storageStore = useStorageStore();

  const applications = ref<ApplicationResp[]>([]);
  const loadingApplications = ref(false);
  const loadError = ref('');
  let loadRequestSeq = 0;
  let active = true;

  const applicationId = computed(() => String(route.query.application_id || ''));
  const applicationOptions = computed(() =>
    applications.value.map((application) => ({
      value: application.id,
      label: application.name,
    }))
  );

  function rememberApplication(projectId: string, id: string) {
    storageStore.setItem(applicationVersionsApplicationIdKey(projectId), id);
  }

  function resolveApplicationId(projectId: string, items: ApplicationResp[]): string {
    if (items.length === 0) {
      return '';
    }
    const ids = new Set(items.map((item) => item.id));
    const fromQuery = String(route.query.application_id || '');
    if (fromQuery && ids.has(fromQuery)) {
      return fromQuery;
    }
    const fromStorage = storageStore.getItem<string>(
      applicationVersionsApplicationIdKey(projectId)
    );
    if (fromStorage && ids.has(fromStorage)) {
      return fromStorage;
    }
    return items[0]?.id ?? '';
  }

  async function syncApplicationQuery(id: string) {
    const projectId = projectStore.activeProjectId;
    if (!active || route.name !== 'Versions' || !projectId) {
      return;
    }
    const nextQuery = id ? { application_id: id } : {};
    const current = String(route.query.application_id || '');
    if (current === id) {
      return;
    }
    await router.replace({ path: projectPath(projectId, '/versions'), query: nextQuery });
  }

  async function loadApplications() {
    const requestSeq = ++loadRequestSeq;
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      applications.value = [];
      loadingApplications.value = false;
      loadError.value = '';
      await syncApplicationQuery('');
      return;
    }
    loadingApplications.value = true;
    loadError.value = '';
    try {
      const response = await applicationApi.list(projectId, { per_page: 100 });
      if (!active || requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      applications.value = response.items;
      const selected = resolveApplicationId(projectId, applications.value);
      if (selected) {
        rememberApplication(projectId, selected);
      }
      await syncApplicationQuery(selected);
    } catch {
      if (!active || requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      applications.value = [];
      loadError.value = t('application.toast.loadFailed');
      toast.error(loadError.value);
    } finally {
      if (active && requestSeq === loadRequestSeq) {
        loadingApplications.value = false;
      }
    }
  }

  function handleApplicationChange(value: ComboboxOptionValue) {
    const id = String(value || '');
    const projectId = projectStore.activeProjectId;
    if (projectId && id) {
      rememberApplication(projectId, id);
    }
    void syncApplicationQuery(id);
  }

  watch(
    () => projectStore.activeProjectId,
    () => {
      void loadApplications();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
  });
</script>
