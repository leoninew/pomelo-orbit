<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader
        :items="[]"
        :title="vm.registry?.name ?? t('artifactRegistry.detailTitle')"
      />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="vm.registry"
          type="button"
          class="app-button-danger"
          :disabled="vm.operating"
          @click="vm.openDeleteModal"
        >
          <Trash2 class="size-4" aria-hidden="true" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button" @click="vm.goBack">
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <DetailInfoCard
      :title="t('artifactRegistry.basicInfo')"
      :loading="vm.detailLoading"
      :editable="Boolean(vm.registry)"
      :disabled="vm.operating"
      @edit="vm.openEditModal"
    >
      <AppEmptyState
        v-if="!vm.projectStore.activeProjectId"
        :message="t('artifactRegistry.selectProjectFirst')"
        size="compact"
      />
      <div v-else-if="vm.detailError" class="flex flex-col items-center gap-3 py-10 text-center">
        <p class="text-sm text-destructive" role="alert">{{ vm.detailError }}</p>
        <button
          type="button"
          class="app-button"
          :disabled="vm.detailLoading"
          @click="vm.fetchRegistry"
        >
          {{ t('common.retry') }}
        </button>
      </div>
      <dl v-else-if="vm.registry" class="app-detail-info-grid">
        <div>
          <dt>{{ t('artifactRegistry.fields.id') }}</dt>
          <dd class="break-all">{{ vm.registry.id }}</dd>
        </div>
        <div>
          <dt>{{ t('artifactRegistry.fields.name') }}</dt>
          <dd class="break-words">{{ vm.registry.name }}</dd>
        </div>
        <div>
          <dt>{{ t('artifactRegistry.fields.host') }}</dt>
          <dd class="break-all">{{ vm.registry.host }}</dd>
        </div>
        <div>
          <dt>{{ t('artifactRegistry.fields.namespace') }}</dt>
          <dd class="break-all">{{ vm.registry.namespace || t('artifactRegistry.none') }}</dd>
        </div>
        <div>
          <dt>{{ t('artifactRegistry.fields.pushCredential') }}</dt>
          <dd class="break-words">
            <router-link
              v-if="vm.registry.push_credential_id && vm.projectStore.activeProjectId"
              :to="
                projectPath(
                  vm.projectStore.activeProjectId,
                  `/repository-credential/${encodeURIComponent(vm.registry.push_credential_id)}`
                )
              "
              class="app-link"
            >
              {{ vm.registry.push_credential_name || vm.registry.push_credential_id }}
            </router-link>
            <span v-else class="text-muted-foreground">
              {{ t('artifactRegistry.unconfigured') }}
            </span>
          </dd>
        </div>
        <div>
          <dt>{{ t('artifactRegistry.fields.pullCredential') }}</dt>
          <dd class="break-words">
            <router-link
              v-if="vm.registry.pull_credential_id && vm.projectStore.activeProjectId"
              :to="
                projectPath(
                  vm.projectStore.activeProjectId,
                  `/repository-credential/${encodeURIComponent(vm.registry.pull_credential_id)}`
                )
              "
              class="app-link"
            >
              {{ vm.registry.pull_credential_name || vm.registry.pull_credential_id }}
            </router-link>
            <span v-else class="text-muted-foreground">
              {{ t('artifactRegistry.unconfigured') }}
            </span>
          </dd>
        </div>
      </dl>
    </DetailInfoCard>

    <ArtifactRegistryArtifactsCard
      v-model:search="vm.artifactSearch"
      :active-project-id="vm.projectStore.activeProjectId"
      :has-registry="Boolean(vm.registry)"
      :detail-loading="vm.detailLoading"
      :detail-error="vm.detailError"
      :artifacts="vm.artifacts"
      :artifacts-loading="vm.artifactsLoading"
      :artifacts-error="vm.artifactsError"
      :pagination="vm.artifactPagination"
      :total-pages="vm.artifactTotalPages"
      @search="vm.handleArtifactSearch"
      @retry="vm.fetchArtifacts"
      @change-page="vm.goArtifactPage"
      @change-page-size="vm.handleArtifactPageSizeChange"
    />

    <ArtifactRegistryEditorDialog
      v-model:open="vm.isEditModalOpen"
      :project-id="vm.projectStore.activeProjectId"
      :registry="vm.registry"
      @saved="vm.handleEdited"
    />

    <ArtifactRegistryDeleteDialog
      :open="vm.isDeleteModalOpen"
      :registry-name="vm.registry?.name"
      :busy="vm.operating"
      :submit-error="vm.deleteSubmitError"
      @update:open="vm.handleDeleteDialogOpenChange"
      @confirm="vm.handleDelete"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Trash2 } from '@lucide/vue';
  import { reactive } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { projectPath } from '@/router/projectScope';
  import ArtifactRegistryDeleteDialog from './ArtifactRegistryDeleteDialog.vue';
  import ArtifactRegistryEditorDialog from './ArtifactRegistryEditorDialog.vue';
  import ArtifactRegistryArtifactsCard from './components/ArtifactRegistryArtifactsCard.vue';
  import { useArtifactRegistryDetail } from './useArtifactRegistryDetail';

  const props = defineProps<{ id: string }>();
  const { t } = useI18n();
  const vm = reactive(useArtifactRegistryDetail(() => props.id));
</script>
