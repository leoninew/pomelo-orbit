<template>
  <form class="space-y-4" novalidate @submit.prevent="emit('submit')">
    <EnvironmentTargetFields
      :model-value="form"
      :errors="errors"
      :disabled="operating"
      :local-workspace-root="localWorkspaceRoot"
      :local-display="localDisplay"
      id-prefix="initialization"
    />

    <hr class="border-border" />
    <p v-if="submitError" class="app-field-error" role="alert">
      {{ submitError }}
    </p>
    <div class="flex flex-wrap justify-end gap-2">
      <button
        v-if="isRemoteSsh"
        type="button"
        class="app-button"
        :disabled="operating || loadingSshCommand"
        :aria-busy="loadingSshCommand"
        @click="emit('open-ssh-command')"
      >
        <LoaderCircle v-if="loadingSshCommand" class="size-4 animate-spin" aria-hidden="true" />
        {{ t('project.initialization.sshCommand') }}
      </button>
      <button
        type="submit"
        class="app-button-primary"
        :disabled="operating || loadingSshCommand"
        :aria-busy="isSaving"
      >
        <LoaderCircle v-if="isSaving" class="size-4 animate-spin" aria-hidden="true" />
        {{ t('project.initialization.next') }}
        <ArrowRight v-if="!isSaving" class="size-4" aria-hidden="true" />
      </button>
    </div>
  </form>
</template>

<script setup lang="ts">
  import { ArrowRight, LoaderCircle } from '@lucide/vue';
  import { useI18n } from 'vue-i18n';
  import EnvironmentTargetFields from '@/components/environment/EnvironmentTargetFields.vue';
  import type {
    EnvironmentForm,
    EnvironmentFormErrors,
  } from '@/components/environment/environmentForm';
  import type { EnvironmentResp } from '@/gen/proto/orbit/v1/environment/environment';

  defineProps<{
    form: EnvironmentForm;
    errors: EnvironmentFormErrors;
    operating: boolean;
    loadingSshCommand: boolean;
    isSaving: boolean;
    isRemoteSsh: boolean;
    localWorkspaceRoot: string;
    localDisplay?: EnvironmentResp['local_display'];
    submitError: string;
  }>();

  const emit = defineEmits<{
    'open-ssh-command': [];
    submit: [];
  }>();

  const { t } = useI18n();
</script>
