<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader
        :items="breadcrumbs"
        :title="version?.label || t('application.versionDetail.title')"
      />
      <div class="flex flex-wrap items-center gap-2">
        <button v-if="version" class="app-button" :disabled="operating" @click="previewOpen = true">
          <FileCode2 class="size-4" />
          {{ t('application.detail.actions.preview') }}
        </button>
        <button
          v-if="version && isEditable"
          class="app-button-primary"
          :disabled="operating"
          @click="handlePublish"
        >
          {{ t('application.detail.actions.publish') }}
        </button>
        <button
          v-else-if="version && isPublished"
          class="app-button"
          :disabled="operating"
          @click="handleUnpublish"
        >
          <RotateCcw class="size-4" />
          {{ t('application.detail.actions.unpublish') }}
        </button>
        <button
          v-if="version"
          class="app-button"
          :disabled="operating"
          @click="isForkDialogOpen = true"
        >
          {{ t('application.detail.actions.fork') }}
        </button>
        <button
          v-if="version"
          :disabled="operating"
          class="app-button-danger"
          @click="openDeleteDialog"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button class="app-button" @click="goBack">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loading" size="section" />

    <template v-else-if="version">
      <DetailInfoCard
        :title="t('application.detail.sections.basicInfo')"
        :editable="isEditable"
        :disabled="operating"
        @edit="isBasicDialogOpen = true"
      >
        <dl class="app-detail-info-grid">
          <div>
            <dt class="whitespace-nowrap">{{ t('application.detail.fields.versionLabel') }}</dt>
            <dd>{{ version.label }}</dd>
          </div>
          <div>
            <dt class="whitespace-nowrap">{{ t('common.status') }}</dt>
            <dd>
              <AppBadge variant="pill" :tone="versionStatusTone(version.status)">
                {{ version.status }}
              </AppBadge>
            </dd>
          </div>
          <div>
            <dt class="whitespace-nowrap">{{ t('common.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(version.created_at) }}</dd>
          </div>
          <div v-if="version.note">
            <dt class="whitespace-nowrap">{{ t('application.detail.fields.note') }}</dt>
            <dd>{{ version.note }}</dd>
          </div>
        </dl>
      </DetailInfoCard>
      <VersionComponentsCard
        :project-id="projectStore.activeProjectId ?? ''"
        :version-id="version.id"
        :components="version.components"
        :editable="isEditable"
        :disabled="operating"
        @add="openComponentCreateDialog"
        @edit="openComponentEditDialog"
        @delete="openComponentDeleteDialog"
      />
      <DetailInfoCard
        v-if="version.created_from_version_id"
        :title="t('application.versionDetail.title')"
      >
        <dl class="app-detail-info-grid">
          <div>
            <dt class="whitespace-nowrap">{{ t('application.detail.dialog.forkVersion') }}</dt>
            <dd>
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(
                        projectStore.activeProjectId,
                        `/version/${version.created_from_version_id}`
                      )
                    : '/projects'
                "
                class="app-link"
              >
                {{ version.created_from_version_id }}
              </router-link>
            </dd>
          </div>
        </dl>
      </DetailInfoCard>
    </template>

    <VersionPreviewDrawer
      v-model:open="previewOpen"
      :project-id="projectStore.activeProjectId"
      :version-id="versionId"
      :show-traefik-toggle="isStandardApplication"
    />

    <VersionFormDialog
      v-model:open="isBasicDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version="version"
      :busy="operating"
      @update:busy="basicBusy = $event"
      @updated="version = $event"
    />

    <ComponentBasicDialog
      v-model:open="isComponentDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version-id="versionId"
      :component="editingComponent"
      :busy="operating"
      @update:busy="componentBusy = $event"
      @saved="handleComponentSaved"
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
            name: pendingDeleteComponent?.name || '-',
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

    <VersionForkDialog
      v-model:open="isForkDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version="version"
      :busy="operating"
      @update:busy="forkBusy = $event"
      @forked="openForkedVersion($event.id)"
    />

    <AppDialog
      :open="isDeleteDialogOpen"
      :title="t('application.detail.dialog.deleteVersion')"
      :busy="operating"
      width-class="w-[min(420px,calc(100vw-32px))]"
      @update:open="setDeleteDialogOpen"
    >
      <p class="text-sm text-muted-foreground">
        {{
          t('application.detail.dialog.deleteVersionConfirm', {
            label: version?.label || '-',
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
          @cancel="setDeleteDialogOpen(false)"
          @confirm="handleDeleteOk"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, FileCode2, RotateCcw, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { applicationApi } from '@/api/application/application';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useToast } from '@/composables/useToast';
  import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
  import type { VersionComponentResp, VersionResp } from '@/gen/proto/orbit/v1/application/version';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { versionStatusTone } from '@/utils/status';
  import { formatTime } from '@/utils/time';
  import ComponentBasicDialog from './components/ComponentBasicDialog.vue';
  import VersionComponentsCard from './components/VersionComponentsCard.vue';
  import VersionForkDialog from './components/VersionForkDialog.vue';
  import VersionFormDialog from './components/VersionFormDialog.vue';
  import VersionPreviewDrawer from './components/VersionPreviewDrawer.vue';

  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();

  const versionId = computed(() => String(route.params.id || ''));

  const loading = ref(false);
  let loadRequestSeq = 0;

  const localOperating = ref(false);
  const basicBusy = ref(false);
  const componentBusy = ref(false);
  const forkBusy = ref(false);
  const operating = computed(
    () => localOperating.value || basicBusy.value || componentBusy.value || forkBusy.value
  );

  const version = ref<VersionResp>();
  const application = ref<ApplicationResp>();
  const breadcrumbs = computed(() => {
    const currentVersion = version.value;
    const currentApplication = application.value;
    const projectId = projectStore.activeProjectId;
    if (!currentVersion || !currentApplication || !projectId) {
      return [];
    }
    return [
      {
        label: currentApplication.name,
        to: projectPath(projectId, `/application/${currentApplication.id}`),
      },
    ];
  });

  const previewOpen = ref(false);
  const isBasicDialogOpen = ref(false);
  const isComponentDialogOpen = ref(false);
  const editingComponent = ref<VersionComponentResp>();
  const isComponentDeleteDialogOpen = ref(false);
  const pendingDeleteComponent = ref<VersionComponentResp>();
  const componentDeleteError = ref('');
  const isForkDialogOpen = ref(false);
  const isDeleteDialogOpen = ref(false);
  const deleteVersionError = ref('');

  const isEditable = computed(() => version.value?.status === 'unpublished');
  const isPublished = computed(() => version.value?.status === 'published');
  const isStandardApplication = computed(() => application.value?.kind === 'standard');

  function closeOverlays() {
    previewOpen.value = false;
    isBasicDialogOpen.value = false;
    isComponentDialogOpen.value = false;
    editingComponent.value = undefined;
    cancelComponentDeletion();
    isForkDialogOpen.value = false;
    setDeleteDialogOpen(false);
  }

  async function fetchVersion() {
    const requestSeq = ++loadRequestSeq;
    const currentVersionId = versionId.value;
    const projectId = projectStore.activeProjectId;
    if (!currentVersionId) {
      version.value = undefined;
      application.value = undefined;
      loading.value = false;
      return;
    }
    if (!projectId) {
      version.value = undefined;
      application.value = undefined;
      loading.value = false;
      toast.error(t('application.toast.selectProjectRequired'));
      return;
    }
    loading.value = true;
    try {
      const currentVersion = await applicationApi.getVersion(projectId, currentVersionId);
      if (
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        versionId.value !== currentVersionId
      ) {
        return;
      }
      const loadedApplication = await applicationApi.get(projectId, currentVersion.application_id);
      if (
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        versionId.value !== currentVersionId
      ) {
        return;
      }
      version.value = currentVersion;
      application.value = loadedApplication;
    } catch {
      if (
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        versionId.value !== currentVersionId
      ) {
        return;
      }
      toast.error(t('application.toast.loadVersionsFailed'));
      await router.push(projectPath(projectId, '/applications'));
    } finally {
      if (requestSeq === loadRequestSeq) {
        loading.value = false;
      }
    }
  }

  function openForkedVersion(id: string) {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, `/version/${id}`) : '/projects');
  }

  function goBack() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      void router.push('/projects');
      return;
    }
    const appId = version.value?.application_id;
    if (appId) {
      void router.push(projectPath(projectId, `/application/${appId}`));
      return;
    }
    void router.push(projectPath(projectId, '/applications'));
  }

  function openComponentCreateDialog() {
    editingComponent.value = undefined;
    isComponentDialogOpen.value = true;
  }

  function openComponentEditDialog(component: VersionComponentResp) {
    editingComponent.value = component;
    isComponentDialogOpen.value = true;
  }

  function handleComponentSaved(saved: VersionComponentResp) {
    if (version.value) {
      const components = version.value.components;
      const index = components.findIndex((item) => item.id === saved.id);
      if (index !== -1) {
        components.splice(index, 1, saved);
      } else {
        components.push(saved);
      }
      components.sort((a, b) => a.name.localeCompare(b.name));
    }
    editingComponent.value = undefined;
  }

  function openComponentDeleteDialog(component: VersionComponentResp) {
    pendingDeleteComponent.value = component;
    componentDeleteError.value = '';
    isComponentDeleteDialogOpen.value = true;
  }

  function cancelComponentDeletion() {
    isComponentDeleteDialogOpen.value = false;
    pendingDeleteComponent.value = undefined;
    componentDeleteError.value = '';
  }

  async function deleteComponent() {
    const target = pendingDeleteComponent.value;
    if (!target || operating.value) {
      return;
    }
    componentDeleteError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      componentDeleteError.value = t('application.toast.selectProjectRequired');
      return;
    }
    localOperating.value = true;
    try {
      await applicationApi.deleteVersionComponent(projectId, versionId.value, target.id);
      if (version.value) {
        const index = version.value.components.findIndex((item) => item.id === target.id);
        if (index !== -1) {
          version.value.components.splice(index, 1);
        }
      }
      cancelComponentDeletion();
      toast.success(t('application.toast.updateSuccess'));
    } catch (error) {
      componentDeleteError.value =
        error instanceof Error ? error.message : t('application.toast.updateFailed');
    } finally {
      localOperating.value = false;
    }
  }

  async function handlePublish() {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error(t('application.toast.selectProjectRequired'));
      return;
    }
    localOperating.value = true;
    try {
      version.value = await applicationApi.publishVersion(projectId, versionId.value);
      toast.success(t('application.toast.publishSuccess'));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('application.toast.publishFailed'));
    } finally {
      localOperating.value = false;
    }
  }

  async function handleUnpublish() {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error(t('application.toast.selectProjectRequired'));
      return;
    }
    localOperating.value = true;
    try {
      version.value = await applicationApi.unpublishVersion(projectId, versionId.value);
      toast.success(t('application.toast.unpublishSuccess'));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('application.toast.unpublishFailed'));
    } finally {
      localOperating.value = false;
    }
  }

  function openDeleteDialog() {
    deleteVersionError.value = '';
    isDeleteDialogOpen.value = true;
  }

  function setDeleteDialogOpen(open: boolean) {
    isDeleteDialogOpen.value = open;
    if (!open) {
      deleteVersionError.value = '';
    }
  }

  async function handleDeleteOk() {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      deleteVersionError.value = t('application.toast.selectProjectRequired');
      return;
    }
    localOperating.value = true;
    try {
      await applicationApi.deleteVersion(projectId, versionId.value);
      toast.success(t('application.toast.deleteVersionSuccess'));
      setDeleteDialogOpen(false);
      goBack();
    } catch (error) {
      deleteVersionError.value =
        error instanceof Error ? error.message : t('application.toast.deleteVersionFailed');
    } finally {
      localOperating.value = false;
    }
  }

  watch(
    () => [versionId.value, projectStore.activeProjectId] as const,
    () => {
      closeOverlays();
      version.value = undefined;
      application.value = undefined;
      void fetchVersion();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    loadRequestSeq += 1;
  });
</script>
