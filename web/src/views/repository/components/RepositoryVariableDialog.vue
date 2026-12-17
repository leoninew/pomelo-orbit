<template>
  <AppDialog
    :open="open"
    :title="mode === 'add' ? t('repository.variables.add') : t('repository.variables.edit')"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="handleSubmit">
      <div class="space-y-1.5">
        <label :for="`${idPrefix}-name`" class="app-field-label block">
          {{ t('repository.variables.name') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          v-if="mode === 'edit'"
          :id="`${idPrefix}-name`"
          :model-value="form.name"
          type="text"
          disabled
        />
        <template v-else>
          <AppInput
            :id="`${idPrefix}-name`"
            v-model="form.name"
            type="text"
            :placeholder="t('repository.placeholders.variableName')"
            :disabled="busy"
            :class="nameError ? 'app-input-error' : ''"
            :aria-invalid="nameError ? 'true' : undefined"
            :aria-describedby="nameError ? `${idPrefix}-name-error` : undefined"
            @input="nameError = ''"
          />
          <p v-if="nameError" :id="`${idPrefix}-name-error`" class="app-field-error" role="alert">
            {{ nameError }}
          </p>
        </template>
      </div>

      <div class="space-y-1.5">
        <label :for="`${idPrefix}-value`" class="app-field-label block">
          {{ t('repository.variables.value') }}
        </label>
        <AppInput
          :id="`${idPrefix}-value`"
          v-model="form.value"
          :type="form.secret ? 'password' : 'text'"
          :disabled="busy"
        />
      </div>

      <div class="space-y-1.5">
        <label :for="`${idPrefix}-description`" class="app-field-label block">
          {{ t('repository.variables.description') }}
        </label>
        <AppInput
          :id="`${idPrefix}-description`"
          v-model="form.description"
          type="text"
          :disabled="busy"
        />
      </div>

      <label :for="`${idPrefix}-secret`" class="flex items-center gap-2 text-sm text-foreground">
        <input
          :id="`${idPrefix}-secret`"
          v-model="form.secret"
          type="checkbox"
          class="app-checkbox"
          :disabled="busy"
        />
        {{ t('repository.variables.secret') }}
      </label>

      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>

    <p v-if="submitError" class="app-field-error mt-3" role="alert">
      {{ submitError }}
    </p>

    <template #footer>
      <AppDialogActions :busy="busy" @cancel="handleOpenChange(false)" @confirm="handleSubmit" />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import { validateRepositoryVariableName } from '../repositoryForm';

  export interface RepositoryVariableDraft {
    name: string;
    value: string;
    description: string;
    secret: boolean;
  }

  const props = defineProps<{
    open: boolean;
    mode: 'add' | 'edit';
    initialVariable?: RepositoryVariableDraft | null;
    existingNames?: string[];
    busy?: boolean;
    submitError?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: RepositoryVariableDraft];
  }>();

  const { t } = useI18n();
  const idPrefix = computed(() =>
    props.mode === 'add' ? 'add-repository-variable' : 'edit-repository-variable'
  );

  const form = reactive<RepositoryVariableDraft>({
    name: '',
    value: '',
    description: '',
    secret: false,
  });
  const nameError = ref('');

  function resetForm() {
    if (props.mode === 'edit' && props.initialVariable) {
      Object.assign(form, {
        name: props.initialVariable.name,
        value: props.initialVariable.value,
        description: props.initialVariable.description,
        secret: props.initialVariable.secret,
      });
    } else {
      Object.assign(form, {
        name: '',
        value: '',
        description: '',
        secret: false,
      });
    }
    nameError.value = '';
  }

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && props.busy) {
      return;
    }
    emit('update:open', nextOpen);
  }

  function handleSubmit() {
    if (props.busy) {
      return;
    }
    if (props.mode === 'add') {
      nameError.value = validateRepositoryVariableName(form.name, props.existingNames ?? [], t);
      if (nameError.value) {
        return;
      }
    }
    emit('submit', {
      name: form.name.trim(),
      value: form.value,
      description: form.description.trim(),
      secret: form.secret,
    });
  }

  watch(
    () => props.open,
    (open) => {
      if (open) {
        resetForm();
      } else {
        nameError.value = '';
      }
    },
    { immediate: true }
  );
</script>
