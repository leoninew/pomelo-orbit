<template>
  <div class="grid gap-4 sm:grid-cols-2">
    <div class="space-y-1.5">
      <label class="app-field-label block" :for="id('target-type')">
        {{ t('project.environment.targetType') }}
        <span class="text-destructive">*</span>
      </label>
      <SelectControl
        :id="id('target-type')"
        :model-value="form.targetType"
        :options="targetTypeOptions"
        :disabled="disabled"
        @update:model-value="updateTargetType"
      />
    </div>
    <template v-if="form.targetType === 'local'">
      <div class="space-y-1.5 sm:col-span-2">
        <label class="app-field-label block" :for="id('workspace-root')">
          {{ t('project.environment.workspaceRoot') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          :id="id('workspace-root')"
          v-model="form.workspaceRoot"
          :class="errors.workspaceRoot ? 'app-input-error' : ''"
          :placeholder="workspacePlaceholder"
          :disabled="disabled"
          :aria-invalid="errors.workspaceRoot ? 'true' : undefined"
          :aria-describedby="errors.workspaceRoot ? id('workspace-root-error') : undefined"
          @input="errors.workspaceRoot = ''"
        />
        <p
          v-if="errors.workspaceRoot"
          :id="id('workspace-root-error')"
          class="app-field-error"
          role="alert"
        >
          {{ errors.workspaceRoot }}
        </p>
      </div>
    </template>
    <template v-else>
      <div class="space-y-1.5">
        <div class="flex items-center gap-1.5">
          <label class="app-field-label" :for="id('host-identity-policy')">
            {{ t('project.environment.hostIdentityPolicy') }}
          </label>
          <AppTooltip :content="t('project.environment.hostIdentityPolicyHint')">
            <button
              type="button"
              class="app-icon-button size-4 cursor-help"
              :aria-label="t('project.environment.hostIdentityPolicy')"
            >
              <CircleHelp class="size-4" aria-hidden="true" />
            </button>
          </AppTooltip>
        </div>
        <SelectControl
          :id="id('host-identity-policy')"
          v-model="form.hostIdentityPolicy"
          :options="hostIdentityPolicyOptions"
          :disabled="disabled"
        />
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block" :for="id('platform')">
          {{ t('project.environment.platform') }}
          <span class="text-destructive">*</span>
        </label>
        <SelectControl
          :id="id('platform')"
          :model-value="form.platform"
          :options="platformOptions"
          :disabled="disabled"
          @update:model-value="updatePlatform"
        />
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block" :for="id('host')">
          {{ t('project.environment.host') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          :id="id('host')"
          v-model="form.host"
          :class="errors.host ? 'app-input-error' : ''"
          :placeholder="hostPlaceholder"
          :disabled="disabled"
          :aria-invalid="errors.host ? 'true' : undefined"
          :aria-describedby="errors.host ? id('host-error') : undefined"
          @input="errors.host = ''"
        />
        <p v-if="errors.host" :id="id('host-error')" class="app-field-error" role="alert">
          {{ errors.host }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block" :for="id('port')">
          {{ t('project.environment.port') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          :id="id('port')"
          v-model.number="form.port"
          type="number"
          min="1"
          max="65535"
          :class="errors.port ? 'app-input-error' : ''"
          :disabled="disabled"
          :aria-invalid="errors.port ? 'true' : undefined"
          :aria-describedby="errors.port ? id('port-error') : undefined"
          @input="errors.port = ''"
        />
        <p v-if="errors.port" :id="id('port-error')" class="app-field-error" role="alert">
          {{ errors.port }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block" :for="id('username')">
          {{ t('project.environment.username') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          :id="id('username')"
          v-model="form.username"
          :class="errors.username ? 'app-input-error' : ''"
          :placeholder="usernamePlaceholder"
          :disabled="disabled"
          :aria-invalid="errors.username ? 'true' : undefined"
          :aria-describedby="errors.username ? id('username-error') : undefined"
          @input="errors.username = ''"
        />
        <p v-if="errors.username" :id="id('username-error')" class="app-field-error" role="alert">
          {{ errors.username }}
        </p>
      </div>
      <div class="space-y-1.5 sm:col-span-2">
        <label class="app-field-label block" :for="id('workspace-root')">
          {{ t('project.environment.workspaceRoot') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          :id="id('workspace-root')"
          v-model="form.workspaceRoot"
          :class="errors.workspaceRoot ? 'app-input-error' : ''"
          :placeholder="workspacePlaceholder"
          :disabled="disabled"
          :aria-invalid="errors.workspaceRoot ? 'true' : undefined"
          :aria-describedby="errors.workspaceRoot ? id('workspace-root-error') : undefined"
          @input="errors.workspaceRoot = ''"
        />
        <p
          v-if="errors.workspaceRoot"
          :id="id('workspace-root-error')"
          class="app-field-error"
          role="alert"
        >
          {{ errors.workspaceRoot }}
        </p>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { CircleHelp } from '@lucide/vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import type { EnvironmentLocalDisplayResp } from '@/gen/proto/orbit/v1/environment/environment';
  import {
    applyEnvironmentPlatform,
    applyEnvironmentTargetType,
    emptyEnvironmentFormErrors,
    environmentWorkspacePlaceholder,
    type EnvironmentForm,
    type EnvironmentFormErrors,
    type EnvironmentPlatform,
    type EnvironmentTargetType,
  } from '@/components/environment/environmentForm';

  const form = defineModel<EnvironmentForm>({ required: true });
  const errors = defineModel<EnvironmentFormErrors>('errors', { required: true });

  const props = withDefaults(
    defineProps<{
      disabled?: boolean;
      localWorkspaceRoot?: string;
      localDisplay?: EnvironmentLocalDisplayResp;
      idPrefix?: string;
    }>(),
    {
      disabled: false,
      localWorkspaceRoot: '',
      idPrefix: 'environment',
    }
  );

  const { t } = useI18n();
  const targetTypeOptions = computed(() => [
    { value: 'local', label: t('project.environment.targetTypes.local') },
    { value: 'ssh', label: t('project.environment.targetTypes.ssh') },
  ]);
  const platformOptions = computed(() => [
    { value: 'linux', label: t('project.environment.platforms.linux') },
    { value: 'windows', label: t('project.environment.platforms.windows') },
  ]);
  const hostIdentityPolicyOptions = computed(() => [
    { value: 'negotiated', label: t('project.environment.hostIdentityPolicies.negotiated') },
    { value: 'stable', label: t('project.environment.hostIdentityPolicies.stable') },
  ]);
  const workspacePlaceholder = computed(() =>
    environmentWorkspacePlaceholder(form.value, props.localWorkspaceRoot)
  );
  const hostPlaceholder = computed(() => t('project.environment.hostPlaceholder'));
  const usernamePlaceholder = computed(() => t('project.environment.usernamePlaceholder'));

  function id(suffix: string) {
    return `${props.idPrefix}-${suffix}`;
  }

  function clearErrors() {
    Object.assign(errors.value, emptyEnvironmentFormErrors());
  }

  function updateTargetType(value: string | number) {
    Object.assign(
      form.value,
      applyEnvironmentTargetType(
        form.value,
        String(value) as EnvironmentTargetType,
        props.localDisplay,
        props.localWorkspaceRoot
      )
    );
    clearErrors();
  }

  function updatePlatform(value: string | number) {
    const platform = String(value) as EnvironmentPlatform;
    if (platform === form.value.platform) {
      return;
    }
    Object.assign(form.value, applyEnvironmentPlatform(form.value, platform, props.localDisplay));
    errors.value.workspaceRoot = '';
    errors.value.host = '';
    errors.value.username = '';
  }
</script>
