<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader
        :items="vm.breadcrumbs"
        :title="vm.detail?.version_component?.name || t('service.componentDetail.title')"
      />
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="app-button-primary"
          :disabled="vm.operating || !vm.detail"
          @click="vm.save"
        >
          <Save class="size-4" aria-hidden="true" />
          {{ t('common.save') }}
        </button>
        <button type="button" class="app-button" @click="vm.goBack">
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="vm.loading" size="section" />

    <template v-else-if="vm.detail && vm.draft">
      <ServiceComponentRuntimeCard
        :rows="vm.runtimeRows"
        :editing-key="vm.editingRuntimeKey"
        :editing-value="vm.editingRuntimeValue"
        :operating="vm.operating"
        :field-error="vm.runtimeIdentityError"
        @update:editing-value="vm.editingRuntimeValue = $event"
        @edit="vm.startRuntimeEdit"
        @cancel="vm.cancelRuntimeEdit"
        @reset="vm.resetRuntime"
      />

      <ServiceComponentEndpointsCard
        :rows="vm.endpointRows"
        :operating="vm.operating"
        @edit="vm.openEndpointDialog"
        @reset="vm.resetEndpointToVersion"
      />

      <EnvironmentVariableListEditor
        :title="t('environment.title')"
        :rows="vm.environmentEditorRows"
        :saved-rows="vm.savedEnvironmentEditorRows"
        :disabled="vm.operating"
        :allow-add="false"
        :allow-remove="false"
        :default-values="vm.environmentDefaultValues"
        :default-value-label="t('service.componentDetail.defaultValue')"
        :value-label="t('service.componentDetail.currentValue')"
        :deleted-row-ids="vm.deletedEnvironmentRowIds"
        :resettable-row-ids="vm.resettableEnvironmentRowIds"
        :reset-label="t('service.componentDetail.reset')"
        :dirty="vm.environmentDirty"
        @update:rows="vm.updateEnvironmentRows"
        @reset:row="vm.resetEnvironmentRow"
        @save="vm.persistComponentEnvironment"
      />

      <ServiceComponentMountsCard
        :rows="vm.mountRows"
        :operating="vm.operating"
        @edit="vm.openMountDialog"
        @reset="vm.resetMountToVersion"
      />

      <ServiceComponentResourcesCard
        :fields="vm.resourceFields"
        :deleted="vm.resourceDeleted"
        :editing-key="vm.editingResourceKey"
        :editing-value="vm.editingResourceValue"
        :operating="vm.operating"
        @update:editing-value="vm.editingResourceValue = $event"
        @edit="vm.startResourceEdit"
        @cancel="vm.cancelResourceEdit"
        @reset="vm.resetResourceToVersion"
        @reset-all="vm.resetResourcesToVersion"
      />
    </template>

    <ServiceComponentMountDialog
      :open="vm.mountDialogOpen"
      :mount="vm.editingMount"
      :busy="vm.operating"
      @update:open="vm.mountDialogOpen = $event"
      @confirm="vm.saveMountDialog"
    />

    <ServiceComponentEndpointDialog
      :open="vm.endpointDialogOpen"
      :endpoint="vm.editingEndpointRow"
      :busy="vm.operating"
      @update:open="vm.setEndpointDialogOpen"
      @confirm="vm.saveEndpointDialog"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Save } from '@lucide/vue';
  import { reactive } from 'vue';
  import { useI18n } from 'vue-i18n';
  import EnvironmentVariableListEditor from '@/components/environment/EnvironmentVariableListEditor.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import ServiceComponentEndpointDialog from './components/ServiceComponentEndpointDialog.vue';
  import ServiceComponentEndpointsCard from './components/ServiceComponentEndpointsCard.vue';
  import ServiceComponentMountsCard from './components/ServiceComponentMountsCard.vue';
  import ServiceComponentResourcesCard from './components/ServiceComponentResourcesCard.vue';
  import ServiceComponentRuntimeCard from './components/ServiceComponentRuntimeCard.vue';
  import ServiceComponentMountDialog from './ServiceComponentMountDialog.vue';
  import { useServiceComponentDetail } from './useServiceComponentDetail';

  const { t } = useI18n();
  const vm = reactive(useServiceComponentDetail());
</script>
