<template>
  <div class="flex flex-col gap-4 text-sm">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader
        :items="breadcrumbs"
        :title="component?.name || t('application.componentDetail.title')"
      />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="canEdit && component"
          class="app-button-danger"
          :disabled="operating"
          @click="deleteDialogOpen = true"
        >
          <Trash2 class="size-4" />
          {{ t('application.componentDetail.actions.delete') }}
        </button>
        <button class="app-button" @click="goBack">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </header>

    <AppLoadingState v-if="loading" size="section" />

    <AppTabs
      v-else-if="version && component"
      v-model="activeTab"
      :items="tabItems"
      :aria-label="t('application.componentDetail.title')"
      scrollable
      class="flex min-w-0 flex-col gap-4"
      content-class="flex flex-col gap-4 outline-none"
    >
      <template #runtime>
        <DetailInfoCard
          :title="t('application.componentDetail.sections.basic')"
          :editable="canEdit"
          :disabled="operating"
          @edit="basicDialogOpen = true"
        >
          <dl class="app-detail-fields grid grid-cols-1 gap-x-8 gap-y-3 sm:grid-cols-2">
            <div class="min-w-0">
              <dt>{{ t('application.detail.fields.component') }}</dt>
              <dd class="break-words">{{ component.name }}</dd>
            </div>
            <div class="min-w-0">
              <dt>{{ t('application.componentDetail.fields.artifactRegistry') }}</dt>
              <dd class="break-words">
                <router-link
                  v-if="component.artifact_registry_id && projectStore.activeProjectId"
                  :to="
                    projectPath(
                      projectStore.activeProjectId,
                      `/artifact-registry/${encodeURIComponent(component.artifact_registry_id)}`
                    )
                  "
                  class="app-link"
                >
                  {{ component.artifact_registry_name || component.artifact_registry_id }}
                </router-link>
                <span v-else class="text-muted-foreground">
                  {{ t('application.componentDetail.fields.publicImage') }}
                </span>
              </dd>
            </div>
            <div class="min-w-0 sm:col-span-2">
              <dt>{{ t('application.detail.fields.image') }}</dt>
              <dd class="break-all">{{ component.image }}</dd>
            </div>
            <template
              v-if="
                component.artifact_id ||
                component.artifact_image_ref ||
                component.artifact_source_commit_sha ||
                component.artifact_local_image_sha256
              "
            >
              <div v-if="component.artifact_image_ref" class="min-w-0 sm:col-span-2">
                <dt>{{ t('application.componentDetail.fields.artifactImageRef') }}</dt>
                <dd class="break-all">
                  <router-link
                    v-if="component.artifact_id && projectStore.activeProjectId"
                    :to="{
                      path: projectPath(
                        projectStore.activeProjectId,
                        `/artifact/${encodeURIComponent(component.artifact_id)}`
                      ),
                      query: component.artifact_registry_id ? { scope: 'shared' } : undefined,
                    }"
                    class="app-link"
                  >
                    {{ component.artifact_image_ref }}
                  </router-link>
                  <span v-else>{{ component.artifact_image_ref }}</span>
                </dd>
              </div>
              <div v-if="component.artifact_source_commit_sha" class="min-w-0 sm:col-span-2">
                <dt>{{ t('application.componentDetail.fields.artifactCommitSha') }}</dt>
                <dd class="app-code-content break-all">
                  {{ component.artifact_source_commit_sha }}
                </dd>
              </div>
              <div v-if="component.artifact_local_image_sha256" class="min-w-0 sm:col-span-2">
                <dt>{{ t('application.componentDetail.fields.imageSha256') }}</dt>
                <dd class="app-code-content break-all">
                  {{ component.artifact_local_image_sha256 }}
                </dd>
              </div>
            </template>
            <div>
              <dt>{{ t('application.componentDetail.fields.pullPolicy') }}</dt>
              <dd>{{ component.pull_policy }}</dd>
            </div>
            <div>
              <dt>{{ t('application.componentDetail.fields.restartPolicy') }}</dt>
              <dd>{{ component.restart_policy || t('common.notSet') }}</dd>
            </div>
            <div class="min-w-0 sm:col-span-2">
              <dt>{{ t('application.componentDetail.fields.containerEntrypoint') }}</dt>
              <dd v-if="!component.entrypoint">{{ t('common.notSet') }}</dd>
              <dd v-else class="app-code-content whitespace-pre-wrap break-words">
                {{ component.entrypoint }}
              </dd>
            </div>
            <div class="min-w-0 sm:col-span-2">
              <dt>{{ t('application.componentDetail.fields.command') }}</dt>
              <dd v-if="!component.command">{{ t('common.notSet') }}</dd>
              <dd v-else class="app-code-content whitespace-pre-wrap break-words">
                {{ component.command }}
              </dd>
            </div>
          </dl>
        </DetailInfoCard>

        <DetailInfoCard
          :title="t('application.componentDetail.sections.identity')"
          :editable="canEdit"
          :disabled="operating"
          @edit="identityDialogOpen = true"
        >
          <dl class="app-detail-fields grid grid-cols-1 gap-x-8 gap-y-3 sm:grid-cols-2">
            <div class="min-w-0">
              <dt>{{ t('application.componentDetail.fields.user') }}</dt>
              <dd class="break-words">{{ component.user || t('common.notSet') }}</dd>
            </div>
            <div class="min-w-0">
              <dt>{{ t('application.componentDetail.fields.groupAdd') }}</dt>
              <dd class="whitespace-pre-wrap break-words">
                {{ component.group_add.join(', ') || t('common.notSet') }}
              </dd>
            </div>
          </dl>
        </DetailInfoCard>

        <ComponentHealthcheckSection
          :component="component"
          :project-id="projectStore.activeProjectId"
          :version-id="versionId"
          :editable="canEdit"
          :busy="operating"
          @saved="applyUpdatedComponent"
          @update:busy="sectionBusy = $event"
        />

        <ComponentDependenciesSection
          :component="component"
          :project-id="projectStore.activeProjectId"
          :version-id="versionId"
          :dependency-names="dependencyNames"
          :editable="canEdit"
          :busy="operating"
          @saved="applyUpdatedComponent"
          @update:busy="sectionBusy = $event"
        />
      </template>

      <template #connectivity>
        <ComponentEndpointsSection
          :component="component"
          :project-id="projectStore.activeProjectId"
          :version-id="versionId"
          :editable="canEdit"
          :busy="operating"
          @saved="applyUpdatedComponent"
          @update:busy="sectionBusy = $event"
        />

        <EnvironmentVariableListEditor
          :rows="environmentRows"
          :saved-rows="savedEnvironmentRows"
          :title="t('environment.title')"
          :disabled="operating"
          :editable="canEdit"
          @update:rows="environmentRows = $event"
          @save="persistEnvironment"
        />
      </template>

      <template #mounts>
        <ComponentMountsSection
          :component="component"
          :project-id="projectStore.activeProjectId"
          :version-id="versionId"
          :editable="canEdit"
          :busy="operating"
          @saved="applyUpdatedComponent"
          @update:busy="sectionBusy = $event"
        />

        <ComponentTmpfsSection
          :component="component"
          :project-id="projectStore.activeProjectId"
          :version-id="versionId"
          :editable="canEdit"
          :busy="operating"
          @saved="applyUpdatedComponent"
          @update:busy="sectionBusy = $event"
        />
      </template>

      <template #advanced>
        <ComponentResourcesSection
          :component="component"
          :project-id="projectStore.activeProjectId"
          :version-id="versionId"
          :editable="canEdit"
          :busy="operating"
          @saved="applyUpdatedComponent"
          @update:busy="sectionBusy = $event"
        />

        <ComponentDevicesSection
          :component="component"
          :project-id="projectStore.activeProjectId"
          :version-id="versionId"
          :editable="canEdit"
          :busy="operating"
          @saved="applyUpdatedComponent"
          @update:busy="sectionBusy = $event"
        />

        <ComponentUlimitsSection
          :component="component"
          :project-id="projectStore.activeProjectId"
          :version-id="versionId"
          :editable="canEdit"
          :busy="operating"
          @saved="applyUpdatedComponent"
          @update:busy="sectionBusy = $event"
        />
      </template>
    </AppTabs>

    <ComponentBasicDialog
      v-model:open="basicDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version-id="versionId"
      :component="component"
      :busy="operating"
      @update:busy="basicBusy = $event"
      @saved="applyUpdatedComponent"
    />

    <ComponentIdentityDialog
      v-model:open="identityDialogOpen"
      :project-id="projectStore.activeProjectId"
      :version-id="versionId"
      :component="component"
      :busy="operating"
      @update:busy="identityBusy = $event"
      @saved="applyUpdatedComponent"
    />

    <AppDialog
      v-model:open="deleteDialogOpen"
      :title="t('application.componentDetail.actions.delete')"
      :busy="operating"
      width-class="w-[min(420px,calc(100vw-32px))]"
    >
      <p class="text-sm text-muted-foreground">
        {{ t('application.componentDetail.deleteDescription', { name: component?.name || '-' }) }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="deleteDialogOpen = false"
          @confirm="remove"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Trash2 } from '@lucide/vue';
  import AppTabs from '@/components/ui/AppTabs.vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { applicationApi } from '@/api/application/application';
  import EnvironmentVariableListEditor from '@/components/environment/EnvironmentVariableListEditor.vue';
  import {
    cloneEnvironmentVariableRows,
    environmentVariableRowsFromEntries,
    type EnvironmentVariableEntry,
    type EnvironmentVariableListRow,
  } from '@/components/environment/environmentVariableList';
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
  import ComponentBasicDialog from './components/ComponentBasicDialog.vue';
  import ComponentDependenciesSection from './components/ComponentDependenciesSection.vue';
  import ComponentDevicesSection from './components/ComponentDevicesSection.vue';
  import ComponentEndpointsSection from './components/ComponentEndpointsSection.vue';
  import ComponentHealthcheckSection from './components/ComponentHealthcheckSection.vue';
  import ComponentIdentityDialog from './components/ComponentIdentityDialog.vue';
  import ComponentMountsSection from './components/ComponentMountsSection.vue';
  import ComponentResourcesSection from './components/ComponentResourcesSection.vue';
  import ComponentTmpfsSection from './components/ComponentTmpfsSection.vue';
  import ComponentUlimitsSection from './components/ComponentUlimitsSection.vue';

  type ComponentTab = 'runtime' | 'connectivity' | 'mounts' | 'advanced';

  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();

  const versionId = computed(() => String(route.params.versionId || ''));
  const componentId = computed(() => String(route.params.componentId || ''));

  const loading = ref(false);
  let loadRequestSeq = 0;

  const localOperating = ref(false);
  const basicBusy = ref(false);
  const identityBusy = ref(false);
  const sectionBusy = ref(false);
  const operating = computed(
    () => localOperating.value || basicBusy.value || identityBusy.value || sectionBusy.value
  );

  const version = ref<VersionResp>();
  const application = ref<ApplicationResp>();
  const component = ref<VersionComponentResp>();
  const environmentRows = ref<EnvironmentVariableListRow[]>([]);
  const savedEnvironmentRows = ref<EnvironmentVariableListRow[]>([]);
  const activeTab = ref<ComponentTab>('runtime');
  const basicDialogOpen = ref(false);
  const identityDialogOpen = ref(false);
  const deleteDialogOpen = ref(false);

  const canEdit = computed(() => version.value?.status === 'unpublished');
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
      {
        label: currentVersion.label,
        to: projectPath(projectId, `/version/${currentVersion.id}`),
      },
    ];
  });

  const tabItems = computed(() => [
    { value: 'runtime', label: t('application.componentDetail.tabs.runtime') },
    { value: 'connectivity', label: t('application.componentDetail.tabs.connectivity') },
    { value: 'mounts', label: t('application.componentDetail.tabs.mounts') },
    { value: 'advanced', label: t('application.componentDetail.tabs.advanced') },
  ]);

  const dependencyNames = computed(() =>
    (version.value?.components ?? [])
      .filter((item) => item.id !== componentId.value)
      .map((item) => item.name)
  );

  function setEnvironmentRows(entries: EnvironmentVariableEntry[]) {
    const rows = environmentVariableRowsFromEntries(entries, 'version-component-environment');
    environmentRows.value = rows;
    savedEnvironmentRows.value = cloneEnvironmentVariableRows(rows);
  }

  function applyUpdatedComponent(updated: VersionComponentResp) {
    component.value = updated;
    setEnvironmentRows(updated.env);
  }

  function closeDialogs() {
    basicDialogOpen.value = false;
    identityDialogOpen.value = false;
    deleteDialogOpen.value = false;
  }

  async function fetchData() {
    const requestSeq = ++loadRequestSeq;
    const currentVersionId = versionId.value;
    const currentComponentId = componentId.value;
    const projectId = projectStore.activeProjectId;
    if (!currentVersionId || !currentComponentId) {
      version.value = undefined;
      application.value = undefined;
      component.value = undefined;
      loading.value = false;
      return;
    }
    if (!projectId) {
      version.value = undefined;
      application.value = undefined;
      component.value = undefined;
      loading.value = false;
      toast.error(t('application.toast.selectProjectRequired'));
      return;
    }
    loading.value = true;
    try {
      const loadedVersion = await applicationApi.getVersion(projectId, currentVersionId);
      if (
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        versionId.value !== currentVersionId ||
        componentId.value !== currentComponentId
      ) {
        return;
      }
      const [loadedApplication, loadedComponent] = await Promise.all([
        applicationApi.get(projectId, loadedVersion.application_id),
        applicationApi.getVersionComponent(projectId, currentVersionId, currentComponentId),
      ]);
      if (
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        versionId.value !== currentVersionId ||
        componentId.value !== currentComponentId
      ) {
        return;
      }
      version.value = loadedVersion;
      application.value = loadedApplication;
      applyUpdatedComponent(loadedComponent);
    } catch (error) {
      if (
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        versionId.value !== currentVersionId ||
        componentId.value !== currentComponentId
      ) {
        return;
      }
      toast.error(
        error instanceof Error ? error.message : t('application.toast.loadVersionsFailed')
      );
      await router.replace(projectPath(projectId, `/version/${currentVersionId}`));
    } finally {
      if (requestSeq === loadRequestSeq) {
        loading.value = false;
      }
    }
  }

  async function persistEnvironment(entries: EnvironmentVariableEntry[]) {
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
      const updated = await applicationApi.updateVersionComponentEnv(
        projectId,
        versionId.value,
        componentId.value,
        { env: entries }
      );
      applyUpdatedComponent(updated);
      toast.success(t('application.toast.updateSuccess'));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('application.toast.updateFailed'));
    } finally {
      localOperating.value = false;
    }
  }

  async function remove() {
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
      await applicationApi.deleteVersionComponent(projectId, versionId.value, componentId.value);
      deleteDialogOpen.value = false;
      toast.success(t('application.toast.updateSuccess'));
      await router.replace(projectPath(projectId, `/version/${versionId.value}`));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('application.toast.updateFailed'));
    } finally {
      localOperating.value = false;
    }
  }

  function goBack() {
    const projectId = projectStore.activeProjectId;
    void router.push(
      projectId ? projectPath(projectId, `/version/${versionId.value}`) : '/projects'
    );
  }

  watch(
    () => [versionId.value, componentId.value, projectStore.activeProjectId] as const,
    () => {
      closeDialogs();
      version.value = undefined;
      application.value = undefined;
      component.value = undefined;
      void fetchData();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    loadRequestSeq += 1;
  });
</script>
