<template>
  <AppDialog
    :open="open"
    :title="t('application.componentDetail.sections.identity')"
    width-class="w-[min(480px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form class="space-y-3" novalidate @submit.prevent="submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <ComponentIdentityFields v-model:user="user" v-model:groups="groupAdd" />
      <p v-if="submitError" class="app-field-error" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.save')"
        @cancel="close"
        @confirm="submit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import ComponentIdentityFields from '@/components/application/ComponentIdentityFields.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import { componentFormFromResponse, componentIdentityRequestFromForm } from '../componentForm';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      versionId: string;
      component: VersionComponentResp | undefined;
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:busy': [busy: boolean];
    saved: [component: VersionComponentResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();

  const saving = ref(false);
  const user = ref('');
  const groupAdd = ref('');
  const submitError = ref('');

  const isBusy = computed(() => saving.value || props.busy);

  watch(
    () => [props.open, props.component] as const,
    ([open, component]) => {
      submitError.value = '';
      if (open && component) {
        const next = componentFormFromResponse(component);
        user.value = next.user;
        groupAdd.value = next.group_add;
      }
    },
    { immediate: true }
  );

  function close() {
    if (!saving.value) {
      emit('update:open', false);
    }
  }

  function handleOpenChange(openValue: boolean) {
    if (!openValue) {
      close();
    }
  }

  async function submit() {
    const target = props.component;
    if (!target || !props.versionId || isBusy.value) {
      return;
    }
    submitError.value = '';
    const result = componentIdentityRequestFromForm({
      user: user.value,
      group_add: groupAdd.value,
    });
    if (!result.valid) {
      return;
    }
    if (!props.projectId) {
      submitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await applicationApi.updateVersionComponentIdentity(
        props.projectId,
        props.versionId,
        target.id,
        result.value
      );
      emit('saved', updated);
      emit('update:open', false);
      toast.success(t('application.toast.updateSuccess'));
    } catch (error) {
      submitError.value =
        error instanceof Error ? error.message : t('application.toast.updateFailed');
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }
</script>
