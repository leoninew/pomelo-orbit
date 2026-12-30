<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="t('deployment.detail.title')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="vm.deployment && !vm.isCompleteDeployment"
          type="button"
          class="app-icon-button size-9"
          :title="t(vm.isAutoRefreshing ? 'logs.pauseDetailRefresh' : 'logs.resumeDetailRefresh')"
          :aria-label="
            t(vm.isAutoRefreshing ? 'logs.pauseDetailRefresh' : 'logs.resumeDetailRefresh')
          "
          :aria-pressed="vm.isAutoRefreshing"
          @click="vm.toggleAutoRefresh"
        >
          <Loader2 class="size-4" :class="vm.isAutoRefreshing ? 'animate-spin' : ''" />
        </button>
        <button
          v-if="vm.isCancelable"
          type="button"
          class="app-button-danger"
          :disabled="vm.isCancelling"
          @click="vm.openCancelDialog"
        >
          <X class="size-4" />
          {{ t('common.cancel') }}
        </button>
        <button
          v-if="vm.deployment && vm.isCompleteDeployment"
          type="button"
          class="app-button-danger"
          :disabled="vm.isDeleting"
          @click="vm.openDeleteDialog"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button
          v-if="vm.canReadAssistant && vm.deployment && vm.deployment.id === vm.deploymentId"
          type="button"
          class="app-button"
          @click="vm.investigateDeployment(vm.deployment)"
        >
          {{ t('assistant.investigateWithAI') }}
        </button>
        <button type="button" class="app-button" @click="vm.goBack">
          <ArrowLeft class="size-4" />
          {{ vm.backButtonText }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="vm.loadStatus === 'loading'" size="section" />

    <div v-else-if="vm.deployment" class="flex min-h-0 flex-1 flex-col gap-4">
      <DeploymentInfoCards
        :deployment="vm.deployment"
        :deployment-id="vm.deploymentId"
        :active-project-id="vm.projectStore.activeProjectId"
        :service-label="vm.serviceLabel"
        :deployment-status-tone="vm.deploymentStatusTone"
        :deployment-pull-policy="vm.deploymentPullPolicy"
      />

      <DetailInfoCard
        class="flex min-h-[360px] min-w-0 flex-1 flex-col"
        :title="t('deployment.detail.sections.operationLogs')"
      >
        <template #actions>
          <LogActions
            :state="vm.operationLogState"
            @find="operationLogView?.find()"
            @follow="operationLogView?.follow()"
          />
          <button
            v-if="vm.deployment.operation_type !== 'stop'"
            type="button"
            class="app-icon-button"
            :title="t('service.logs.title')"
            :aria-label="t('service.logs.title')"
            @click="vm.isContainerLogDrawerOpen = true"
          >
            <ScrollText class="size-4" />
          </button>
        </template>
        <LogView ref="operationLogView" :state="vm.operationLogState" />
      </DetailInfoCard>
    </div>

    <LogDrawer
      v-model:open="vm.isContainerLogDrawerOpen"
      :title="t('service.logs.title')"
      :state="vm.containerLogState"
    />

    <DeploymentActionDialogs
      :cancel-open="vm.isCancelDialogOpen"
      :delete-open="vm.isDeleteDialogOpen"
      :deployment-id="vm.deploymentId"
      :service-label="vm.serviceLabel"
      :is-cancelling="vm.isCancelling"
      :is-deleting="vm.isDeleting"
      :cancel-error="vm.cancelSubmitError"
      :delete-error="vm.deleteSubmitError"
      @update:cancel-open="vm.handleCancelDialogOpenChange"
      @update:delete-open="vm.handleDeleteDialogOpenChange"
      @confirm-cancel="vm.handleCancel"
      @confirm-delete="vm.handleDelete"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Loader2, ScrollText, Trash2, X } from '@lucide/vue';
  import { reactive, ref } from 'vue';
  import { useI18n } from 'vue-i18n';
  import LogActions from '@/components/log/LogActions.vue';
  import LogDrawer from '@/components/log/LogDrawer.vue';
  import LogView from '@/components/log/LogView.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import DeploymentActionDialogs from './components/DeploymentActionDialogs.vue';
  import DeploymentInfoCards from './components/DeploymentInfoCards.vue';
  import { useDeploymentDetail } from './useDeploymentDetail';

  const { t } = useI18n();
  const operationLogView = ref<InstanceType<typeof LogView>>();
  const vm = reactive(useDeploymentDetail());
</script>
