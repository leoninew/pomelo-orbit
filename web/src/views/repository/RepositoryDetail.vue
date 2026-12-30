<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader
        :items="[]"
        :title="detail.repository?.name ?? t('repository.detailTitle')"
      />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="detail.repository"
          type="button"
          class="app-button-primary"
          :disabled="detail.operating"
          @click="detail.openEditDialog"
        >
          <Pencil class="size-4" />
          {{ t('common.edit') }}
        </button>
        <router-link
          v-if="detail.repository && detail.projectStore.activeProjectId"
          :to="{
            path: projectPath(detail.projectStore.activeProjectId, '/pipeline-run'),
            query: { repository_id: detail.repository.id },
          }"
          class="app-button"
        >
          <History class="size-4" />
          {{ t('repository.runHistory') }}
        </router-link>
        <button
          v-if="detail.repository"
          type="button"
          class="app-button-danger"
          :disabled="detail.operating"
          @click="detail.openDeleteDialog"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button" @click="detail.goToRepositories">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="detail.loadStatus === 'loading'" size="section" />
    <section
      v-else-if="detail.loadStatus === 'error'"
      class="app-surface space-y-4 p-6 text-center"
    >
      <p class="text-sm text-destructive" role="alert">
        {{ detail.loadError || t('repository.loadDetailFailed') }}
      </p>
      <button type="button" class="app-button" @click="detail.fetchRepository">
        {{ t('common.retry') }}
      </button>
    </section>

    <template v-else-if="detail.repository">
      <RepositoryInfoCards
        :repository="detail.repository"
        :active-project-id="detail.projectStore.activeProjectId"
      />

      <DetailInfoCard :title="t('repository.variablesConfig')">
        <template #actions>
          <button
            type="button"
            class="app-button-primary"
            :disabled="detail.operating"
            @click="variables.openAddVariableDialog"
          >
            <Plus class="size-4" />
            {{ t('repository.variables.add') }}
          </button>
        </template>
        <VariableDeclarationsTable
          :variables="variables.repositoryVariables"
          :readonly="false"
          :disabled="detail.operating"
          @edit="variables.openEditVariableDialog"
          @delete="variables.deleteVariable"
        />
      </DetailInfoCard>
    </template>

    <RepositoryFormDialog
      :open="detail.isEditDialogOpen"
      :repository="detail.repository"
      :project-id="detail.projectStore.activeProjectId"
      :busy="detail.operating"
      :field-errors="detail.editFieldErrors"
      :submit-error="detail.editFormError"
      @update:open="detail.handleEditDialogOpenChange"
      @clear-submit-error="detail.editFormError = ''"
      @submit="detail.handleEditOk"
    />

    <RepositoryDeleteDialog
      :open="detail.isDeleteDialogOpen"
      :repository-name="detail.repository?.name"
      :busy="detail.operating"
      :submit-error="detail.deleteSubmitError"
      @update:open="detail.handleDeleteDialogOpenChange"
      @confirm="detail.handleDeleteOk"
    />

    <RepositoryVariableDialog
      :open="variables.isAddVariableDialogOpen"
      mode="add"
      :existing-names="variables.existingVariableNames"
      :busy="detail.operating"
      :submit-error="variables.addVariableSubmitError"
      @update:open="variables.handleAddVariableDialogOpenChange"
      @submit="variables.handleAddVariableOk"
    />

    <RepositoryVariableDialog
      :open="variables.isEditVariableDialogOpen"
      mode="edit"
      :initial-variable="variables.editingVariableDraft"
      :busy="detail.operating"
      :submit-error="variables.editVariableSubmitError"
      @update:open="variables.handleEditVariableDialogOpenChange"
      @submit="variables.handleEditVariableOk"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, History, Pencil, Plus, Trash2 } from '@lucide/vue';
  import { reactive } from 'vue';
  import { useI18n } from 'vue-i18n';
  import VariableDeclarationsTable from '@/components/pipeline/VariableDeclarationsTable.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { projectPath } from '@/router/projectScope';
  import RepositoryDeleteDialog from './components/RepositoryDeleteDialog.vue';
  import RepositoryFormDialog from './components/RepositoryFormDialog.vue';
  import RepositoryInfoCards from './components/RepositoryInfoCards.vue';
  import RepositoryVariableDialog from './components/RepositoryVariableDialog.vue';
  import { useRepositoryDetail } from './useRepositoryDetail';
  import { useRepositoryDetailVariables } from './useRepositoryDetailVariables';

  const { t } = useI18n();

  const detailState = useRepositoryDetail();
  const variablesState = useRepositoryDetailVariables({
    repository: detailState.repository,
    repositoryId: detailState.repositoryId,
    operating: detailState.operating,
    executeOp: detailState.executeOp,
    isCurrentContext: detailState.isCurrentContext,
  });
  detailState.startWatching(variablesState.resetVariableState);

  const detail = reactive(detailState);
  const variables = reactive(variablesState);
</script>
