<template>
  <div class="flex flex-col gap-4">
    <ApplicationDetailHeader
      v-model:search-text="explorer.versionSearchText"
      :versions-only="versionsOnly"
      :has-application="Boolean(explorer.application)"
      :application-name="explorer.application?.name"
      :loading="explorer.versionListLoading"
      :busy="actions.operating"
      @search="explorer.handleVersionSearch"
      @create-version="actions.openCreateVersionModal"
      @edit-app="actions.openEditModal"
      @delete-app="actions.openDeleteModal"
      @back="explorer.goToApplications"
    />

    <AppLoadingState v-if="explorer.basicInfoLoading" size="section" />

    <div v-else-if="explorer.application" class="flex flex-col gap-4">
      <div class="min-w-0">
        <AppLoadingState v-if="explorer.versionListLoading" size="section" />
        <div v-else-if="explorer.versionListError" class="py-8 text-center text-sm">
          <p class="text-destructive">{{ t('application.toast.loadVersionsFailed') }}</p>
          <button type="button" class="app-button mt-3" @click="explorer.loadVersions()">
            {{ t('common.retry') }}
          </button>
        </div>
        <div
          v-else
          class="grid min-h-[420px] grid-cols-1 lg:grid-cols-[minmax(240px,300px)_minmax(0,1fr)]"
        >
          <div class="min-w-0 border-b border-border lg:border-b-0 lg:border-r lg:pr-3">
            <div class="max-h-80 overflow-y-auto lg:max-h-[680px]">
              <AppEmptyState v-if="explorer.versions.length === 0" size="compact" />
              <ApplicationVersionTree
                v-else
                :versions="explorer.versions"
                :details="explorer.versionDetails"
                :load-states="explorer.versionDetailLoadState"
                :expanded-id="explorer.expandedVersionId"
                :selection="explorer.selection"
                :busy="actions.operating"
                @create-component="
                  actions.handleNodeAction('create-component', { versionId: $event })
                "
                @select="explorer.selectNode"
                @toggle="explorer.toggleVersionComponents"
                @retry="explorer.loadVersionDetails"
              />
            </div>
          </div>
          <div class="min-w-0 py-4 lg:py-0 lg:pl-5">
            <AppLoadingState v-if="explorer.selectedDetailState === 'loading'" size="section" />
            <div
              v-else-if="explorer.selectedDetailState === 'error'"
              class="py-8 text-center text-sm"
            >
              <p class="text-destructive">
                {{ t('application.detail.explorer.loadDetailsFailed') }}
              </p>
              <button
                v-if="explorer.selection"
                type="button"
                class="app-button mt-3"
                @click="explorer.loadVersionDetails(explorer.selection.versionId)"
              >
                {{ t('common.retry') }}
              </button>
            </div>
            <ApplicationNodeDetails
              v-else-if="explorer.selectedVersion"
              :project-id="projectStore.activeProjectId ?? ''"
              :version="explorer.selectedVersion"
              :component="explorer.selectedComponent"
              :busy="actions.operating"
              @action="explorer.selection && actions.handleNodeAction($event, explorer.selection)"
            />
            <ApplicationBasicInfoCard
              v-else-if="!explorer.selection"
              :application="explorer.application"
              :editable="!versionsOnly"
              :disabled="actions.operating"
              @edit="actions.openEditModal"
            />
            <AppEmptyState
              v-else
              size="compact"
              :message="t('application.detail.explorer.selectNode')"
            />
          </div>
        </div>
        <ListPagination
          class="!border-t-0"
          :current="explorer.versionPagination.current"
          :page-size="explorer.versionPagination.pageSize"
          :total="explorer.versionPagination.total"
          :total-pages="explorer.versionTotalPages"
          standalone
          @change-page="explorer.handleVersionPageChange"
          @change-page-size="explorer.handleVersionPageSizeChange"
        />
      </div>
    </div>

    <ApplicationEditDialog
      v-if="!versionsOnly"
      v-model:open="actions.isEditDialogOpen"
      :application="explorer.application"
      :project-id="projectStore.activeProjectId"
      :busy="actions.operating"
      @update:busy="actions.editBusy = $event"
      @saved="explorer.application = $event"
    />

    <ApplicationConfirmDialogs
      :versions-only="versionsOnly"
      :busy="actions.operating"
      :delete-app-open="actions.isDeleteDialogOpen"
      :application-name="explorer.application?.name"
      :delete-app-error="actions.deleteApplicationError"
      :delete-version-open="actions.isDeleteVersionDialogOpen"
      :pending-version-label="actions.pendingDeleteVersion?.label"
      :delete-version-error="actions.deleteVersionError"
      :delete-component-open="actions.isComponentDeleteDialogOpen"
      :pending-component-name="actions.pendingComponent?.name"
      :delete-component-error="actions.componentDeleteError"
      @update:delete-app-open="actions.isDeleteDialogOpen = $event"
      @confirm-delete-app="actions.handleDeleteOk"
      @update:delete-version-open="actions.setDeleteVersionDialogOpen"
      @confirm-delete-version="actions.handleDeleteVersionOk"
      @update:delete-component-open="actions.isComponentDeleteDialogOpen = $event"
      @cancel-delete-component="actions.cancelComponentDeletion"
      @confirm-delete-component="actions.deleteComponent"
    />

    <ComponentBasicDialog
      v-model:open="actions.isComponentEditDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version-id="actions.pendingComponentVersionId"
      :component="actions.pendingComponent"
      :busy="actions.operating"
      @update:busy="actions.componentBasicBusy = $event"
      @saved="actions.handleComponentBasicSaved"
    />

    <ComponentIdentityDialog
      v-model:open="actions.isComponentIdentityDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version-id="actions.pendingComponentVersionId"
      :component="actions.pendingComponent"
      :busy="actions.operating"
      @update:busy="actions.componentIdentityBusy = $event"
      @saved="actions.handleComponentIdentitySaved"
    />

    <VersionFormDialog
      v-model:open="actions.isVersionDialogOpen"
      :project-id="projectStore.activeProjectId"
      :application-id="applicationId"
      :version="actions.editingVersion"
      :busy="actions.operating"
      @update:busy="actions.versionFormBusy = $event"
      @created="explorer.showCreatedVersion"
      @updated="explorer.updateVersion"
    />

    <VersionForkDialog
      v-model:open="actions.isForkDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version="actions.forkingVersion"
      :busy="actions.operating"
      @update:busy="actions.forkBusy = $event"
      @forked="explorer.showCreatedVersion"
    />

    <VersionPreviewDrawer
      v-model:open="actions.previewOpen"
      :project-id="projectStore.activeProjectId"
      :version-id="actions.previewVersionId"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, reactive, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import { useToast } from '@/composables/useToast';
  import { useProjectStore } from '@/stores/project';
  import ApplicationBasicInfoCard from './components/ApplicationBasicInfoCard.vue';
  import ApplicationConfirmDialogs from './components/ApplicationConfirmDialogs.vue';
  import ApplicationDetailHeader from './components/ApplicationDetailHeader.vue';
  import ApplicationEditDialog from './components/ApplicationEditDialog.vue';
  import ApplicationNodeDetails from './components/ApplicationNodeDetails.vue';
  import ApplicationVersionTree from './components/ApplicationVersionTree.vue';
  import ComponentBasicDialog from './components/ComponentBasicDialog.vue';
  import ComponentIdentityDialog from './components/ComponentIdentityDialog.vue';
  import VersionForkDialog from './components/VersionForkDialog.vue';
  import VersionFormDialog from './components/VersionFormDialog.vue';
  import VersionPreviewDrawer from './components/VersionPreviewDrawer.vue';
  import { useApplicationDetailActions } from './useApplicationDetailActions';
  import { useApplicationDetailExplorer } from './useApplicationDetailExplorer';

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

  const explorerState = useApplicationDetailExplorer({
    applicationId: () => applicationId.value,
    projectId: () => projectStore.activeProjectId,
    versionsOnly: () => props.versionsOnly,
    router,
    t,
    toast,
  });
  const explorer = reactive(explorerState);

  const actions = reactive(
    useApplicationDetailActions({
      applicationId: () => applicationId.value,
      projectId: () => projectStore.activeProjectId,
      versions: explorerState.versions,
      versionDetails: explorerState.versionDetails,
      versionDetailLoadState: explorerState.versionDetailLoadState,
      selection: explorerState.selection,
      selectNode: explorerState.selectNode,
      updateVersion: explorerState.updateVersion,
      loadVersions: explorerState.loadVersions,
      isActive: explorerState.isActive,
      isCurrentAppContext: explorerState.isCurrentAppContext,
      router,
      t,
      toast,
    })
  );

  watch(
    () => [applicationId.value, projectStore.activeProjectId] as const,
    () => {
      actions.closeOverlays();
      explorer.resetState();
      void explorer.loadPage();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    explorer.dispose();
  });
</script>
