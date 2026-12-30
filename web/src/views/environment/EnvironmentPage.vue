<template>
  <div class="space-y-4">
    <DetailPageHeader :items="[]" :title="t('project.environment.title')" />

    <AppLoadingState v-if="env.loading" size="section" />
    <AppEmptyState v-else-if="!projectStore.activeProjectId" />
    <p v-else-if="env.loadError" class="py-4 text-sm text-destructive" role="alert">
      {{ env.loadError }}
    </p>

    <template v-else-if="env.environment">
      <EnvironmentBasicInfoCard
        :environment="env.environment"
        :active-access="env.activeAccess"
        :project-id="projectStore.activeProjectId"
        :operating="env.operating"
        @edit="env.openEditBaseDialog"
      />

      <DetailInfoCard :title="t('project.environment.sections.accesses')">
        <template #actions>
          <button
            type="button"
            class="app-button-primary"
            :disabled="env.operating"
            @click="env.openCreateAccessDialog"
          >
            <Plus class="size-4" aria-hidden="true" />
            {{ t('common.add') }}
          </button>
        </template>
        <EnvironmentAccessTable
          :environment="env.environment"
          :busy="env.operating"
          :probing-access-id="env.probingAccessId"
          @activate="env.activateAccess"
          @probe="env.probeAccess"
          @ssh-command="env.openSshCommand"
          @edit="env.openEditAccessDialog"
          @delete="env.confirmDeleteAccess"
        />
      </DetailInfoCard>

      <EnvironmentReadinessCard
        :active-access="env.activeAccess"
        :operating="env.operating"
        :can-probe-active-access="env.canProbeActiveAccess"
        :probing-access-id="env.probingAccessId"
        @ssh-command="env.openSshCommand"
        @probe="env.probeAccess"
        @open-terminal="env.showTerminal = true"
      />
    </template>

    <EnvironmentBaseDialog
      :open="env.isBaseDialogOpen"
      :environment="env.environment"
      :busy="env.operating"
      :submit-error="env.baseSubmitError"
      @update:open="env.handleBaseDialogOpenChange"
      @submit="env.saveEnvironmentBase"
    />

    <EnvironmentAccessDialog
      :open="env.isAccessDialogOpen"
      :environment="env.environment"
      :access="env.editingAccess"
      :busy="env.operating"
      :submit-error="env.accessSubmitError"
      @update:open="env.handleAccessDialogOpenChange"
      @create="env.createAccess"
      @update="env.updateAccess"
    />

    <AppDialog
      :open="env.isDeleteDialogOpen"
      :title="t('project.environment.access.deleteTitle')"
      :busy="env.operating"
      width-class="w-[min(420px,calc(100vw-32px))]"
      @update:open="env.handleDeleteDialogOpenChange"
    >
      <p class="text-sm text-foreground">
        {{
          t('project.environment.access.deleteConfirm', {
            name: env.deletingAccess?.name || '',
          })
        }}
      </p>
      <p v-if="env.deleteSubmitError" class="app-field-error mt-3" role="alert">
        {{ env.deleteSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="env.operating"
          variant="destructive"
          :confirm-label="t('common.delete')"
          @cancel="env.handleDeleteDialogOpenChange(false)"
          @confirm="env.deleteAccess"
        />
      </template>
    </AppDialog>

    <SshInitializationCommandDialog
      v-model:open="env.showSshCommandDialog"
      :command="env.sshCommand"
      :loading="env.loadingSshCommand"
      :error="env.sshCommandError"
    />

    <EnvironmentTerminalDrawer
      v-if="env.environment && env.activeAccess && projectStore.activeProjectId"
      :key="env.terminalDrawerKey"
      v-model:open="env.showTerminal"
      :project-id="projectStore.activeProjectId"
      :target-type="env.activeAccess.target_type"
      :access-name="env.activeAccess.name"
      :host="env.activeTerminalHost"
      :username="env.activeTerminalUsername"
    />
  </div>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { onBeforeUnmount, reactive, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import EnvironmentAccessDialog from '@/components/environment/EnvironmentAccessDialog.vue';
  import EnvironmentAccessTable from '@/components/environment/EnvironmentAccessTable.vue';
  import EnvironmentBaseDialog from '@/components/environment/EnvironmentBaseDialog.vue';
  import SshInitializationCommandDialog from '@/components/project/SshInitializationCommandDialog.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useToast } from '@/composables/useToast';
  import { useProjectStore } from '@/stores/project';
  import EnvironmentBasicInfoCard from '@/views/environment/components/EnvironmentBasicInfoCard.vue';
  import EnvironmentReadinessCard from '@/views/environment/components/EnvironmentReadinessCard.vue';
  import EnvironmentTerminalDrawer from '@/views/environment/components/EnvironmentTerminalDrawer.vue';
  import { useEnvironmentPage } from '@/views/environment/useEnvironmentPage';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const env = reactive(
    useEnvironmentPage({
      route,
      router,
      projectStore,
      t,
      toast,
    })
  );

  watch(
    () =>
      [env.environment?.target_revision, env.activeAccess?.id, env.activeAccess?.revision] as const,
    () => {
      env.showTerminal = false;
    }
  );

  watch(
    () => projectStore.activeProjectId,
    () => {
      void env.fetchEnvironment();
    },
    { immediate: true }
  );

  onBeforeUnmount(() => {
    env.dispose();
  });
</script>
