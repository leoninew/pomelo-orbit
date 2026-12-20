<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader
        v-if="!versionsOnly"
        :items="[]"
        :title="application?.name || t('application.detail.title')"
      />
      <div class="flex min-w-0 flex-wrap items-center gap-2" :class="versionsOnly ? 'ml-auto' : ''">
        <SearchControl
          v-model="versionSearchText"
          :placeholder="t('application.detail.searchVersionsPlaceholder')"
          :loading="versionListLoading"
          class="w-72 min-w-0 max-w-full"
          @search="handleVersionSearch"
        />
        <button
          type="button"
          class="app-button-primary"
          :disabled="!application || operating"
          @click="openCreateVersionModal"
        >
          <Plus class="size-4" />
          {{ t('application.detail.dialog.createVersion') }}
        </button>
        <template v-if="!versionsOnly">
          <button
            v-if="application"
            type="button"
            class="app-button"
            :disabled="operating"
            @click="openEditModal"
          >
            <Pencil class="size-4" />
            {{ t('application.detail.dialog.editApplication') }}
          </button>
          <button
            v-if="application"
            type="button"
            :disabled="operating"
            class="app-button-danger"
            @click="openDeleteModal"
          >
            <Trash2 class="size-4" />
            {{ t('common.delete') }}
          </button>
          <button type="button" class="app-button" @click="goToApplications">
            <ArrowLeft class="size-4" />
            {{ t('common.back') }}
          </button>
        </template>
      </div>
    </div>

    <AppLoadingState v-if="basicInfoLoading" size="section" />

    <div v-else-if="application" class="flex flex-col gap-4">
      <div class="min-w-0">
        <AppLoadingState v-if="versionListLoading" size="section" />
        <div v-else-if="versionListError" class="py-8 text-center text-sm">
          <p class="text-destructive">{{ t('application.toast.loadVersionsFailed') }}</p>
          <button type="button" class="app-button mt-3" @click="loadVersions()">
            {{ t('common.retry') }}
          </button>
        </div>
        <div
          v-else
          class="grid min-h-[420px] grid-cols-1 lg:grid-cols-[minmax(240px,300px)_minmax(0,1fr)]"
        >
          <div class="min-w-0 border-b border-border lg:border-b-0 lg:border-r lg:pr-3">
            <div class="max-h-80 overflow-y-auto lg:max-h-[680px]">
              <AppEmptyState v-if="versions.length === 0" size="compact" />
              <ApplicationVersionTree
                v-else
                :versions="versions"
                :details="versionDetails"
                :load-states="versionDetailLoadState"
                :expanded-id="expandedVersionId"
                :selection="selection"
                :busy="operating"
                @create-component="handleNodeAction('create-component', { versionId: $event })"
                @select="selectNode"
                @toggle="toggleVersionComponents"
                @retry="loadVersionDetails"
              />
            </div>
          </div>
          <div class="min-w-0 py-4 lg:py-0 lg:pl-5">
            <AppLoadingState v-if="selectedDetailState === 'loading'" size="section" />
            <div v-else-if="selectedDetailState === 'error'" class="py-8 text-center text-sm">
              <p class="text-destructive">
                {{ t('application.detail.explorer.loadDetailsFailed') }}
              </p>
              <button
                v-if="selection"
                type="button"
                class="app-button mt-3"
                @click="loadVersionDetails(selection.versionId)"
              >
                {{ t('common.retry') }}
              </button>
            </div>
            <ApplicationNodeDetails
              v-else-if="selectedVersion"
              :project-id="projectStore.activeProjectId ?? ''"
              :version="selectedVersion"
              :component="selectedComponent"
              :busy="operating"
              @action="selection && handleNodeAction($event, selection)"
            />
            <DetailInfoCard
              v-else-if="!selection"
              :title="t('application.detail.sections.basicInfo')"
              :editable="!versionsOnly"
              :disabled="operating"
              @edit="openEditModal"
            >
              <dl class="app-detail-info-grid">
                <div>
                  <dt class="whitespace-nowrap">{{ t('common.name') }}</dt>
                  <dd>{{ application.name }}</dd>
                </div>
                <div>
                  <dt class="whitespace-nowrap">{{ t('application.code') }}</dt>
                  <dd>{{ application.code }}</dd>
                </div>
                <div>
                  <dt class="whitespace-nowrap">{{ t('application.kind') }}</dt>
                  <dd>
                    <AppBadge variant="pill" :tone="applicationKindTone(application.kind)">
                      {{ application.kind }}
                    </AppBadge>
                  </dd>
                </div>
                <div>
                  <dt class="whitespace-nowrap">{{ t('common.createdAt') }}</dt>
                  <dd class="text-muted-foreground">{{ formatTime(application.created_at) }}</dd>
                </div>
                <div>
                  <dt class="whitespace-nowrap">{{ t('common.updatedAt') }}</dt>
                  <dd class="text-muted-foreground">{{ formatTime(application.updated_at) }}</dd>
                </div>
              </dl>
            </DetailInfoCard>
            <AppEmptyState
              v-else
              size="compact"
              :message="t('application.detail.explorer.selectNode')"
            />
          </div>
        </div>
        <ListPagination
          class="!border-t-0"
          :current="versionPagination.current"
          :page-size="versionPagination.pageSize"
          :total="versionPagination.total"
          :total-pages="versionTotalPages"
          standalone
          @change-page="handleVersionPageChange"
          @change-page-size="handleVersionPageSizeChange"
        />
      </div>
    </div>

    <ApplicationEditDialog
      v-if="!versionsOnly"
      v-model:open="isEditDialogOpen"
      :application="application"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="editBusy = $event"
      @saved="application = $event"
    />

    <AppDialog
      v-if="!versionsOnly"
      v-model:open="isDeleteDialogOpen"
      :title="t('application.detail.dialog.confirmDelete')"
      :busy="operating"
      width-class="w-[min(420px,calc(100vw-32px))]"
    >
      <p class="mb-4 text-sm text-muted-foreground">
        {{
          t('application.detail.dialog.deleteApplicationConfirm', {
            name: application?.name || '-',
          })
        }}
      </p>
      <p v-if="deleteApplicationError" class="app-field-error mt-3" role="alert">
        {{ deleteApplicationError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="isDeleteDialogOpen = false"
          @confirm="handleDeleteOk"
        />
      </template>
    </AppDialog>

    <AppDialog
      :open="isDeleteVersionDialogOpen"
      :title="t('application.detail.dialog.deleteVersion')"
      :busy="operating"
      width-class="w-[min(420px,calc(100vw-32px))]"
      @update:open="setDeleteVersionDialogOpen"
    >
      <p class="text-sm text-muted-foreground">
        {{
          t('application.detail.dialog.deleteVersionConfirm', {
            label: pendingDeleteVersion?.label || '-',
          })
        }}
      </p>
      <p v-if="deleteVersionError" class="app-field-error" role="alert">
        {{ deleteVersionError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="setDeleteVersionDialogOpen(false)"
          @confirm="handleDeleteVersionOk"
        />
      </template>
    </AppDialog>

    <ComponentBasicDialog
      v-model:open="isComponentEditDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version-id="pendingComponentVersionId"
      :component="pendingComponent"
      :busy="operating"
      @update:busy="componentBasicBusy = $event"
      @saved="handleComponentBasicSaved"
    />

    <ComponentIdentityDialog
      v-model:open="isComponentIdentityDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version-id="pendingComponentVersionId"
      :component="pendingComponent"
      :busy="operating"
      @update:busy="componentIdentityBusy = $event"
      @saved="handleComponentIdentitySaved"
    />

    <AppDialog
      v-model:open="isComponentDeleteDialogOpen"
      :title="t('application.componentDetail.actions.delete')"
      :busy="operating"
      width-class="w-[min(420px,calc(100vw-32px))]"
    >
      <p class="text-sm text-muted-foreground">
        {{
          t('application.componentDetail.deleteDescription', {
            name: pendingComponent?.name || '-',
          })
        }}
      </p>
      <p v-if="componentDeleteError" class="app-field-error mt-3" role="alert">
        {{ componentDeleteError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="cancelComponentDeletion"
          @confirm="deleteComponent"
        />
      </template>
    </AppDialog>

    <VersionFormDialog
      v-model:open="isVersionDialogOpen"
      :project-id="projectStore.activeProjectId"
      :application-id="applicationId"
      :version="editingVersion"
      :busy="operating"
      @update:busy="versionFormBusy = $event"
      @created="showCreatedVersion"
      @updated="updateVersion"
    />

    <VersionForkDialog
      v-model:open="isForkDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version="forkingVersion"
      :busy="operating"
      @update:busy="forkBusy = $event"
      @forked="showCreatedVersion"
    />

    <VersionPreviewDrawer
      v-model:open="previewOpen"
      :project-id="projectStore.activeProjectId"
      :version-id="previewVersionId"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Pencil, Plus, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { applicationApi } from '@/api/application/application';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
  import type { VersionComponentResp, VersionResp } from '@/gen/proto/orbit/v1/application/version';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { applicationKindTone } from '@/utils/status';
  import { formatTime } from '@/utils/time';
  import ApplicationEditDialog from './components/ApplicationEditDialog.vue';
  import ApplicationNodeDetails from './components/ApplicationNodeDetails.vue';
  import ApplicationVersionTree from './components/ApplicationVersionTree.vue';
  import ComponentBasicDialog from './components/ComponentBasicDialog.vue';
  import ComponentIdentityDialog from './components/ComponentIdentityDialog.vue';
  import VersionForkDialog from './components/VersionForkDialog.vue';
  import VersionFormDialog from './components/VersionFormDialog.vue';
  import VersionPreviewDrawer from './components/VersionPreviewDrawer.vue';
  import {
    resolveVersionTreeSelection,
    type VersionTreeLoadState,
    type VersionTreeSelection,
  } from './versionTree';

  const props = withDefaults(
    defineProps<{
      versionsOnly?: boolean;
      applicationId?: string;
    }>(),
    {
      versionsOnly: false,
      applicationId: '',
    }
  );

  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();

  const applicationId = computed(() => props.applicationId || String(route.params.id || ''));

  const basicInfoLoading = ref(false);
  const versionListLoading = ref(false);
  let active = true;
  let appRequestSeq = 0;
  let versionsRequestSeq = 0;
  let detailGeneration = 0;

  function isCurrentAppContext(projectId: string, currentAppId: string): boolean {
    return (
      active && projectStore.activeProjectId === projectId && applicationId.value === currentAppId
    );
  }

  const localOperating = ref(false);
  const editBusy = ref(false);
  const versionFormBusy = ref(false);
  const forkBusy = ref(false);
  const componentBasicBusy = ref(false);
  const componentIdentityBusy = ref(false);
  const operating = computed(
    () =>
      localOperating.value ||
      editBusy.value ||
      versionFormBusy.value ||
      forkBusy.value ||
      componentBasicBusy.value ||
      componentIdentityBusy.value
  );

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

  const previewOpen = ref(false);
  const previewVersionId = ref('');

  const isEditDialogOpen = ref(false);
  const isDeleteDialogOpen = ref(false);
  const isDeleteVersionDialogOpen = ref(false);
  const pendingDeleteVersion = ref<VersionResp | null>(null);
  const deleteVersionError = ref('');
  const deleteApplicationError = ref('');
  const isVersionDialogOpen = ref(false);
  const editingVersion = ref<VersionResp>();
  const isForkDialogOpen = ref(false);
  const forkingVersion = ref<VersionResp>();
  const isComponentEditDialogOpen = ref(false);
  const isComponentIdentityDialogOpen = ref(false);
  const isComponentDeleteDialogOpen = ref(false);
  const pendingComponentVersionId = ref('');
  const pendingComponent = ref<VersionComponentResp>();
  const componentDeleteError = ref('');

  function clearRecordMap<T extends Record<string, unknown>>(target: T) {
    for (const key of Object.keys(target)) {
      delete target[key];
    }
  }

  function closeOverlays() {
    isEditDialogOpen.value = false;
    isDeleteDialogOpen.value = false;
    setDeleteVersionDialogOpen(false);
    isVersionDialogOpen.value = false;
    editingVersion.value = undefined;
    isForkDialogOpen.value = false;
    forkingVersion.value = undefined;
    isComponentEditDialogOpen.value = false;
    isComponentIdentityDialogOpen.value = false;
    cancelComponentDeletion();
    previewOpen.value = false;
    previewVersionId.value = '';
  }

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
    const projectId = projectStore.activeProjectId;
    const currentAppId = applicationId.value;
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
        requestSeq !== appRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        applicationId.value !== currentAppId
      ) {
        return false;
      }
      application.value = data;
      return true;
    } catch {
      if (
        requestSeq !== appRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        applicationId.value !== currentAppId
      ) {
        return false;
      }
      toast.error(t('application.toast.loadDetailFailed'));
      if (!props.versionsOnly) {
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
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/applications') : '/projects');
  }

  async function loadVersions(preferredSelection = selection.value) {
    const requestSeq = ++versionsRequestSeq;
    const projectId = projectStore.activeProjectId;
    const currentAppId = applicationId.value;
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
        requestSeq !== versionsRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        applicationId.value !== currentAppId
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
          requestSeq !== versionsRequestSeq ||
          projectStore.activeProjectId !== projectId ||
          applicationId.value !== currentAppId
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
        requestSeq !== versionsRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        applicationId.value !== currentAppId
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

  async function loadVersionDetails(versionId: string) {
    const state = versionDetailLoadState[versionId];
    if (state === 'loading' || state === 'loaded') {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    const generation = detailGeneration;
    versionDetailLoadState[versionId] = 'loading';
    try {
      const version = await applicationApi.getVersion(projectId, versionId);
      if (generation !== detailGeneration || projectStore.activeProjectId !== projectId) {
        if (versionDetailLoadState[versionId] === 'loading') {
          delete versionDetailLoadState[versionId];
        }
        return;
      }
      versionDetails[versionId] = version;
      versionDetailLoadState[versionId] = 'loaded';
    } catch {
      if (generation !== detailGeneration || projectStore.activeProjectId !== projectId) {
        if (versionDetailLoadState[versionId] === 'loading') {
          delete versionDetailLoadState[versionId];
        }
        return;
      }
      versionDetailLoadState[versionId] = 'error';
    }
  }

  function expandVersion(versionId: string) {
    expandedVersionId.value = versionId;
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

  function handleNodeAction(action: string, node: VersionTreeSelection) {
    if (operating.value) {
      return;
    }
    const version = versions.value.find((item) => item.id === node.versionId);
    if (!version) {
      return;
    }
    const component = node.componentId
      ? versionDetails[node.versionId]?.components.find((item) => item.id === node.componentId)
      : undefined;
    if (node.componentId && !component) {
      return;
    }
    selectNode(node);
    switch (action) {
      case 'edit-identity':
        if (version.status === 'unpublished' && component) {
          openComponentIdentityDialog(version.id, component);
        }
        break;
      case 'edit':
        if (version.status !== 'unpublished') {
          return;
        }
        if (component) {
          openComponentEditDialog(version.id, component);
        } else {
          openEditVersionModal(version);
        }
        break;
      case 'delete':
        if (component) {
          if (version.status === 'unpublished') {
            openComponentDeleteDialog(version.id, component);
          }
        } else {
          openDeleteVersionModal(version);
        }
        break;
      case 'create-component':
        if (version.status === 'unpublished') {
          openComponentCreateDialog(version.id);
        }
        break;
      case 'fork':
        openForkModal(version);
        break;
      case 'preview':
        openPreviewDrawer(version.id);
        break;
      case 'publish':
        void handlePublish(version.id);
        break;
      case 'unpublish':
        void handleUnpublish(version.id);
        break;
    }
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

  function openPreviewDrawer(versionId: string) {
    previewVersionId.value = versionId;
    previewOpen.value = true;
  }

  function openEditModal() {
    isEditDialogOpen.value = true;
  }

  function openDeleteModal() {
    deleteApplicationError.value = '';
    isDeleteDialogOpen.value = true;
  }

  async function handleDeleteOk() {
    if (operating.value) {
      return;
    }
    deleteApplicationError.value = '';
    const projectId = projectStore.activeProjectId;
    const currentAppId = applicationId.value;
    if (!projectId) {
      deleteApplicationError.value = t('application.toast.selectProjectRequired');
      return;
    }
    localOperating.value = true;
    try {
      await applicationApi.delete(projectId, currentAppId);
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      toast.success(t('application.toast.deleteSuccess'));
      isDeleteDialogOpen.value = false;
      await router.push(projectPath(projectId, '/applications'));
    } catch (error) {
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      deleteApplicationError.value =
        error instanceof Error ? error.message : t('application.toast.deleteFailed');
    } finally {
      if (active) {
        localOperating.value = false;
      }
    }
  }

  function openCreateVersionModal() {
    editingVersion.value = undefined;
    isVersionDialogOpen.value = true;
  }

  function openEditVersionModal(version: VersionResp) {
    editingVersion.value = version;
    isVersionDialogOpen.value = true;
  }

  async function showCreatedVersion(version: VersionResp) {
    updateVersion(version);
    versionSearchText.value = '';
    versionPagination.current = 1;
    await loadVersions({ versionId: version.id });
  }

  async function handlePublish(versionId: string) {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const currentAppId = applicationId.value;
    if (!projectId) {
      toast.error(t('application.toast.selectProjectRequired'));
      return;
    }
    localOperating.value = true;
    try {
      const updated = await applicationApi.publishVersion(projectId, versionId);
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      updateVersion(updated);
      toast.success(t('application.toast.publishSuccess'));
    } catch (error) {
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('application.toast.publishFailed'));
    } finally {
      if (active) {
        localOperating.value = false;
      }
    }
  }

  async function handleUnpublish(versionId: string) {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const currentAppId = applicationId.value;
    if (!projectId) {
      toast.error(t('application.toast.selectProjectRequired'));
      return;
    }
    localOperating.value = true;
    try {
      const updated = await applicationApi.unpublishVersion(projectId, versionId);
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      updateVersion(updated);
      toast.success(t('application.toast.unpublishSuccess'));
    } catch (error) {
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('application.toast.unpublishFailed'));
    } finally {
      if (active) {
        localOperating.value = false;
      }
    }
  }

  function openDeleteVersionModal(version: VersionResp) {
    pendingDeleteVersion.value = version;
    deleteVersionError.value = '';
    isDeleteVersionDialogOpen.value = true;
  }

  function setDeleteVersionDialogOpen(open: boolean) {
    isDeleteVersionDialogOpen.value = open;
    if (!open) {
      pendingDeleteVersion.value = null;
      deleteVersionError.value = '';
    }
  }

  async function handleDeleteVersionOk() {
    const target = pendingDeleteVersion.value;
    if (!target || operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const currentAppId = applicationId.value;
    if (!projectId) {
      deleteVersionError.value = t('application.toast.selectProjectRequired');
      return;
    }
    localOperating.value = true;
    try {
      await applicationApi.deleteVersion(projectId, target.id);
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      toast.success(t('application.toast.deleteVersionSuccess'));
      setDeleteVersionDialogOpen(false);
      delete versionDetails[target.id];
      delete versionDetailLoadState[target.id];
      await loadVersions();
    } catch (error) {
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      deleteVersionError.value =
        error instanceof Error ? error.message : t('application.toast.deleteVersionFailed');
    } finally {
      if (active) {
        localOperating.value = false;
      }
    }
  }

  function openComponentCreateDialog(versionId: string) {
    pendingComponentVersionId.value = versionId;
    pendingComponent.value = undefined;
    isComponentEditDialogOpen.value = true;
  }

  function openComponentEditDialog(versionId: string, component: VersionComponentResp) {
    pendingComponentVersionId.value = versionId;
    pendingComponent.value = component;
    isComponentEditDialogOpen.value = true;
  }

  function handleComponentBasicSaved(updated: VersionComponentResp) {
    const versionId = pendingComponentVersionId.value;
    const components = versionDetails[versionId]?.components;
    if (components) {
      const index = components.findIndex((item) => item.id === updated.id);
      if (index !== -1) {
        components.splice(index, 1, updated);
      } else {
        components.push(updated);
      }
      components.sort((a, b) => a.name.localeCompare(b.name));
    }
    selectNode({ versionId, componentId: updated.id });
    pendingComponent.value = undefined;
    pendingComponentVersionId.value = '';
  }

  function openComponentIdentityDialog(versionId: string, component: VersionComponentResp) {
    pendingComponentVersionId.value = versionId;
    pendingComponent.value = component;
    isComponentIdentityDialogOpen.value = true;
  }

  function handleComponentIdentitySaved(updated: VersionComponentResp) {
    const versionId = pendingComponentVersionId.value;
    const components = versionDetails[versionId]?.components;
    if (components) {
      const index = components.findIndex((item) => item.id === updated.id);
      if (index !== -1) {
        components.splice(index, 1, updated);
      }
    }
    pendingComponent.value = undefined;
    pendingComponentVersionId.value = '';
  }

  function openComponentDeleteDialog(versionId: string, component: VersionComponentResp) {
    pendingComponentVersionId.value = versionId;
    pendingComponent.value = component;
    componentDeleteError.value = '';
    isComponentDeleteDialogOpen.value = true;
  }

  function cancelComponentDeletion() {
    isComponentDeleteDialogOpen.value = false;
    pendingComponent.value = undefined;
    pendingComponentVersionId.value = '';
    componentDeleteError.value = '';
  }

  async function deleteComponent() {
    const target = pendingComponent.value;
    const versionId = pendingComponentVersionId.value;
    if (!target || !versionId || operating.value) {
      return;
    }
    componentDeleteError.value = '';
    const projectId = projectStore.activeProjectId;
    const currentAppId = applicationId.value;
    if (!projectId) {
      componentDeleteError.value = t('application.toast.selectProjectRequired');
      return;
    }
    localOperating.value = true;
    try {
      await applicationApi.deleteVersionComponent(projectId, versionId, target.id);
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      const components = versionDetails[versionId]?.components;
      if (components) {
        const index = components.findIndex((item) => item.id === target.id);
        if (index !== -1) {
          components.splice(index, 1);
        }
      }
      if (selection.value?.versionId === versionId && selection.value.componentId === target.id) {
        selection.value = { versionId };
      }
      cancelComponentDeletion();
      toast.success(t('application.toast.updateSuccess'));
    } catch (error) {
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      componentDeleteError.value =
        error instanceof Error ? error.message : t('application.toast.updateFailed');
    } finally {
      if (active) {
        localOperating.value = false;
      }
    }
  }

  function openForkModal(version: VersionResp) {
    forkingVersion.value = version;
    isForkDialogOpen.value = true;
  }

  async function loadPage() {
    const loaded = await fetchApplication();
    if (loaded) {
      await loadVersions();
    }
  }

  watch(
    () => [applicationId.value, projectStore.activeProjectId] as const,
    () => {
      closeOverlays();
      resetState();
      void loadPage();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    appRequestSeq += 1;
    versionsRequestSeq += 1;
    detailGeneration += 1;
  });
</script>
