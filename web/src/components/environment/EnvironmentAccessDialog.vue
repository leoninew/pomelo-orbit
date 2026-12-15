<template>
  <AppDialog
    :open="open"
    :title="
      isEdit
        ? t('project.environment.access.editTitle')
        : t('project.environment.access.createTitle')
    "
    width-class="w-[min(640px,calc(100vw-32px))]"
    @update:open="emit('update:open', $event)"
  >
    <form novalidate @submit.prevent="submit">
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-1.5 sm:col-span-2">
          <label class="app-field-label block" for="environment-access-name">
            {{ t('project.environment.access.name') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="environment-access-name"
            ref="nameInput"
            v-model="form.name"
            :class="errors.name ? 'app-input-error' : ''"
            :placeholder="t('project.environment.access.namePlaceholder')"
            :disabled="busy"
            :aria-invalid="errors.name ? 'true' : undefined"
            :aria-describedby="errors.name ? 'environment-access-name-error' : undefined"
            @input="errors.name = ''"
          />
          <p
            v-if="errors.name"
            id="environment-access-name-error"
            class="app-field-error"
            role="alert"
          >
            {{ errors.name }}
          </p>
        </div>

        <div class="space-y-1.5">
          <label class="app-field-label block" for="environment-access-target-type">
            {{ t('project.environment.targetType') }}
            <span v-if="!isEdit" class="text-destructive">*</span>
          </label>
          <AppInput
            v-if="isEdit"
            id="environment-access-target-type"
            :model-value="t(`project.environment.targetTypes.${form.targetType}`)"
            disabled
          />
          <SelectControl
            v-else
            id="environment-access-target-type"
            :model-value="form.targetType"
            :options="targetTypeOptions"
            :disabled="busy"
            @update:model-value="updateTargetType"
          />
          <p v-if="!isEdit && localUnavailableHint" class="app-field-hint">
            {{ localUnavailableHint }}
          </p>
        </div>

        <template v-if="form.targetType === 'ssh'">
          <div class="space-y-1.5">
            <div class="flex items-center gap-1.5">
              <label class="app-field-label" for="environment-access-host-identity-policy">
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
              id="environment-access-host-identity-policy"
              v-model="form.hostIdentityPolicy"
              :options="hostIdentityPolicyOptions"
              :disabled="busy"
            />
          </div>

          <div class="space-y-1.5">
            <label class="app-field-label block" for="environment-access-host">
              {{ t('project.environment.host') }}
              <span class="text-destructive">*</span>
            </label>
            <AppInput
              id="environment-access-host"
              ref="hostInput"
              v-model="form.host"
              :class="errors.host ? 'app-input-error' : ''"
              :placeholder="t('project.environment.hostPlaceholder')"
              :disabled="busy"
              :aria-invalid="errors.host ? 'true' : undefined"
              :aria-describedby="errors.host ? 'environment-access-host-error' : undefined"
              @input="errors.host = ''"
            />
            <p
              v-if="errors.host"
              id="environment-access-host-error"
              class="app-field-error"
              role="alert"
            >
              {{ errors.host }}
            </p>
          </div>

          <div class="space-y-1.5">
            <label class="app-field-label block" for="environment-access-port">
              {{ t('project.environment.port') }}
              <span class="text-destructive">*</span>
            </label>
            <AppInput
              id="environment-access-port"
              ref="portInput"
              v-model.number="form.port"
              type="number"
              min="1"
              max="65535"
              :class="errors.port ? 'app-input-error' : ''"
              :disabled="busy"
              :aria-invalid="errors.port ? 'true' : undefined"
              :aria-describedby="errors.port ? 'environment-access-port-error' : undefined"
              @input="errors.port = ''"
            />
            <p
              v-if="errors.port"
              id="environment-access-port-error"
              class="app-field-error"
              role="alert"
            >
              {{ errors.port }}
            </p>
          </div>

          <div class="space-y-1.5 sm:col-span-2">
            <label class="app-field-label block" for="environment-access-username">
              {{ t('project.environment.username') }}
              <span class="text-destructive">*</span>
            </label>
            <AppInput
              id="environment-access-username"
              ref="usernameInput"
              v-model="form.username"
              :class="errors.username ? 'app-input-error' : ''"
              :placeholder="t('project.environment.usernamePlaceholder')"
              :disabled="busy"
              :aria-invalid="errors.username ? 'true' : undefined"
              :aria-describedby="errors.username ? 'environment-access-username-error' : undefined"
              @input="errors.username = ''"
            />
            <p
              v-if="errors.username"
              id="environment-access-username-error"
              class="app-field-error"
              role="alert"
            >
              {{ errors.username }}
            </p>
          </div>
        </template>

        <template v-else>
          <div class="space-y-1.5 sm:col-span-2">
            <p v-if="!isEdit && environment?.current_node_id" class="app-field-hint">
              {{
                t('project.environment.access.localNodePreview', {
                  nodeId: environment.current_node_id,
                })
              }}
            </p>
            <p v-else-if="isEdit && access?.local_node_id" class="app-field-hint">
              {{ t('project.environment.access.localNode') }}: {{ access.local_node_id }}
            </p>
            <label
              v-if="canBindUnboundLocalOnEdit"
              class="flex items-center gap-2 text-sm text-foreground"
            >
              <input
                v-model="form.bindToNode"
                type="checkbox"
                class="app-checkbox"
                :disabled="busy"
              />
              <span>
                {{
                  t('project.environment.access.bindToCurrentNode', {
                    nodeId: environment?.current_node_id || '',
                  })
                }}
              </span>
            </label>
          </div>
        </template>

        <div v-if="!isEdit && environment?.current_node_id" class="sm:col-span-2">
          <label class="flex items-center gap-2 text-sm text-foreground">
            <input v-model="form.activate" type="checkbox" class="app-checkbox" :disabled="busy" />
            <span>
              {{
                t('project.environment.access.activateOnCreate', {
                  nodeId: environment.current_node_id,
                })
              }}
            </span>
          </label>
        </div>
      </div>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>
    <p v-if="submitError" class="app-field-error mt-3" role="alert">{{ submitError }}</p>
    <template #footer>
      <AppDialogActions :busy="busy" @cancel="emit('update:open', false)" @confirm="submit" />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { CircleHelp } from '@lucide/vue';
  import { computed, nextTick, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import type {
    EnvironmentAccessCreateReq,
    EnvironmentAccessResp,
    EnvironmentAccessUpdateReq,
    EnvironmentResp,
  } from '@/gen/proto/orbit/v1/environment/environment';
  import {
    accessCreateRequestFromForm,
    accessUpdateRequestFromForm,
    applyAccessTargetType,
    assignEnvironmentAccessFormErrors,
    canCreateLocalAccess,
    emptyEnvironmentAccessForm,
    emptyEnvironmentAccessFormErrors,
    environmentAccessFormHasErrors,
    hasLocalEnvironmentAccess,
    hydrateEnvironmentAccessForm,
    localPlatformMatchesEnvironment,
    validateEnvironmentAccessForm,
    type EnvironmentTargetType,
  } from '@/components/environment/environmentForm';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      environment?: EnvironmentResp;
      access?: EnvironmentAccessResp;
      busy?: boolean;
      submitError?: string;
    }>(),
    {
      busy: false,
      submitError: '',
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    create: [payload: EnvironmentAccessCreateReq];
    update: [accessId: string, payload: EnvironmentAccessUpdateReq];
  }>();

  const { t } = useI18n();
  const form = reactive(emptyEnvironmentAccessForm());
  const errors = reactive(emptyEnvironmentAccessFormErrors());
  const nameInput = ref<{ focus: () => void }>();
  const hostInput = ref<{ focus: () => void }>();
  const portInput = ref<{ focus: () => void }>();
  const usernameInput = ref<{ focus: () => void }>();

  const isEdit = computed(() => Boolean(props.access));
  const localCreatable = computed(() => canCreateLocalAccess(props.environment));

  const targetTypeOptions = computed(() => [
    { value: 'ssh', label: t('project.environment.targetTypes.ssh') },
    {
      value: 'local',
      label: t('project.environment.targetTypes.local'),
      disabled: !localCreatable.value,
    },
  ]);

  const hostIdentityPolicyOptions = computed(() => [
    { value: 'negotiated', label: t('project.environment.hostIdentityPolicies.negotiated') },
    { value: 'stable', label: t('project.environment.hostIdentityPolicies.stable') },
  ]);

  const localUnavailableHint = computed(() => {
    if (!props.environment || localCreatable.value) {
      return '';
    }
    if (hasLocalEnvironmentAccess(props.environment)) {
      return t('project.environment.access.localExistsHint');
    }
    if (!props.environment.current_node_id) {
      return t('project.environment.access.localMissingNodeHint');
    }
    if (!localPlatformMatchesEnvironment(props.environment)) {
      const localPlatform = props.environment.local_display?.platform || '';
      const envPlatform = props.environment.platform || '';
      return t('project.environment.access.localPlatformMismatchHint', {
        localPlatform: localPlatform
          ? t(`project.environment.platforms.${localPlatform}`)
          : t('common.notSet'),
        envPlatform: envPlatform
          ? t(`project.environment.platforms.${envPlatform}`)
          : t('common.notSet'),
      });
    }
    return '';
  });

  const canBindUnboundLocalOnEdit = computed(() =>
    Boolean(
      props.access &&
      props.access.target_type === 'local' &&
      props.access.needs_local_claim &&
      props.access.can_activate_on_node &&
      props.environment?.current_node_id
    )
  );

  const existingAccessNames = computed(() =>
    (props.environment?.accesses ?? [])
      .filter((item) => item.id !== props.access?.id)
      .map((item) => item.name)
  );

  function resetForm() {
    if (props.access) {
      Object.assign(form, hydrateEnvironmentAccessForm(props.access));
    } else {
      Object.assign(
        form,
        emptyEnvironmentAccessForm(
          'ssh',
          props.environment?.local_display,
          props.environment?.platform
        )
      );
    }
    assignEnvironmentAccessFormErrors(errors, emptyEnvironmentAccessFormErrors());
  }

  function updateTargetType(value: string | number) {
    const nextType: EnvironmentTargetType = String(value) === 'local' ? 'local' : 'ssh';
    Object.assign(
      form,
      applyAccessTargetType(
        form,
        nextType,
        props.environment?.local_display,
        props.environment?.platform
      )
    );
    errors.host = '';
    errors.port = '';
    errors.username = '';
  }

  async function focusFirstInvalidField() {
    await nextTick();
    if (errors.name) {
      nameInput.value?.focus();
    } else if (errors.host) {
      hostInput.value?.focus();
    } else if (errors.port) {
      portInput.value?.focus();
    } else if (errors.username) {
      usernameInput.value?.focus();
    }
  }

  async function submit() {
    if (props.busy) {
      return;
    }
    const nextErrors = validateEnvironmentAccessForm(
      form,
      {
        name: t('project.environment.validation.name'),
        nameDuplicate: t('project.environment.validation.nameDuplicate'),
        host: t('project.environment.validation.host'),
        port: t('project.environment.validation.port'),
        username: t('project.environment.validation.username'),
      },
      { existingNames: existingAccessNames.value }
    );
    assignEnvironmentAccessFormErrors(errors, nextErrors);
    if (environmentAccessFormHasErrors(errors)) {
      await focusFirstInvalidField();
      return;
    }
    if (props.access) {
      emit('update', props.access.id, accessUpdateRequestFromForm(form));
    } else {
      emit('create', accessCreateRequestFromForm(form));
    }
  }

  watch(
    () => [props.open, props.access?.id] as const,
    ([open]) => {
      if (open) {
        resetForm();
      } else {
        assignEnvironmentAccessFormErrors(errors, emptyEnvironmentAccessFormErrors());
      }
    },
    { immediate: true }
  );
</script>
