<template>
  <div class="mx-auto max-w-6xl space-y-6">
    <div class="space-y-2">
      <DetailPageHeader :items="[]" :title="t('project.initialization.title')" />
      <p class="max-w-3xl text-sm text-muted-foreground">
        {{ t('project.initialization.description') }}
      </p>
    </div>

    <AppLoadingState v-if="init.loading && !init.status" size="section" />
    <section v-else-if="init.loadError" class="app-surface space-y-4 p-6" aria-live="polite">
      <p class="text-sm text-destructive" role="alert">{{ init.loadError }}</p>
      <button type="button" class="app-button" @click="init.reloadStatus">
        {{ t('common.retry') }}
      </button>
    </section>

    <section
      v-else-if="init.status"
      class="grid items-start gap-6 lg:grid-cols-[15rem_minmax(0,1fr)]"
    >
      <aside class="app-surface p-4 lg:sticky lg:top-6">
        <AppStepper
          :model-value="init.selectedStep"
          :items="init.stepperItems"
          :progress-step="init.progressStep"
          orientation="vertical"
          :linear="false"
          :aria-label="t('project.initialization.title')"
          @update:model-value="init.handleStepChange"
        />
      </aside>

      <div class="app-surface min-w-0">
        <div class="space-y-6 p-5 sm:p-6">
          <InitializationStepEnvironment
            v-if="init.currentStep === 'environment'"
            :form="init.environmentForm"
            :errors="init.environmentErrors"
            :operating="init.operating"
            :loading-ssh-command="init.loadingSshCommand"
            :is-saving="init.activeOperation === 'saving'"
            :is-remote-ssh="init.isRemoteSSH"
            :local-workspace-root="init.localWorkspaceRoot"
            :local-display="init.localDisplay"
            :submit-error="init.environmentSubmitError"
            @open-ssh-command="init.openSshCommand"
            @submit="init.saveEnvironment"
          />

          <InitializationStepProbe
            v-else-if="init.currentStep === 'probe'"
            :target-type="init.environmentForm.targetType"
            :platform="init.environmentForm.platform"
            :probe-status="init.probeStatus"
            :probe-diagnostic="init.probeDiagnostic"
            :probe-last-run="init.probeLastRun"
            :environment-submit-error="init.environmentSubmitError"
            :operating="init.operating"
            :is-probing="init.activeOperation === 'probing'"
            :ci-return-to="init.ciReturnTo"
            :can-continue-to-gateway="init.canContinueToGateway"
            @probe="init.probeEnvironment"
            @continue-ci="init.navigateToCiReturn"
            @next="init.selectStep(3)"
          />

          <InitializationStepGateway
            v-else
            :form="init.gatewayForm"
            :errors="init.gatewayErrors"
            :has-default-dns-api-token="init.hasDefaultDnsApiToken"
            :operating="init.operating"
            :creating="init.activeOperation === 'creating'"
            :submit-error="init.gatewaySubmitError"
            :show-continue-ci="Boolean(init.ciReturnTo && init.status.status === 'needs_gateway')"
            @update-field="init.updateGatewayField"
            @acme-profile-change="init.handleAcmeProfileChange"
            @back="init.selectStep(init.selectedStep - 1)"
            @continue-ci="init.navigateToCiReturn"
            @submit="init.createGateway"
          />
        </div>
      </div>
    </section>

    <SshInitializationCommandDialog
      v-model:open="init.showSshCommandDialog"
      :command="init.sshCommand"
      :loading="init.loadingSshCommand"
      :error="init.sshCommandError"
    />
  </div>
</template>

<script setup lang="ts">
  import { onUnmounted, reactive, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import SshInitializationCommandDialog from '@/components/project/SshInitializationCommandDialog.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppStepper from '@/components/ui/AppStepper.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useToast } from '@/composables/useToast';
  import { useProjectStore } from '@/stores/project';
  import { useProjectInitializationStore } from '@/stores/projectInitialization';
  import InitializationStepEnvironment from './components/InitializationStepEnvironment.vue';
  import InitializationStepGateway from './components/InitializationStepGateway.vue';
  import InitializationStepProbe from './components/InitializationStepProbe.vue';
  import { useProjectInitialization } from './useProjectInitialization';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const initializationStore = useProjectInitializationStore();

  const init = reactive(
    useProjectInitialization({
      route,
      router,
      projectStore,
      initializationStore,
      t,
      toast,
    })
  );

  onUnmounted(() => {
    init.dispose();
  });

  watch(
    () => init.currentProjectId,
    (id) => {
      init.openProject(id);
    },
    { immediate: true }
  );
</script>
