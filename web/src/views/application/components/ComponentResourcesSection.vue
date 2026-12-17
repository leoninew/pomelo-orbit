<template>
  <DetailInfoCard
    :title="t('application.componentDetail.sections.resources')"
    :editable="editable"
    :disabled="busy"
    @edit="openDialog"
  >
    <dl class="app-detail-info-grid">
      <div>
        <dt>{{ t('application.componentDetail.fields.limitCpus') }}</dt>
        <dd>{{ component.resources?.limit_cpus || t('common.notSet') }}</dd>
      </div>
      <div>
        <dt>{{ t('application.componentDetail.fields.limitMemory') }}</dt>
        <dd>{{ component.resources?.limit_memory || t('common.notSet') }}</dd>
      </div>
      <div>
        <dt>{{ t('application.componentDetail.fields.reservationCpus') }}</dt>
        <dd>{{ component.resources?.reservation_cpus || t('common.notSet') }}</dd>
      </div>
      <div>
        <dt>{{ t('application.componentDetail.fields.reservationMemory') }}</dt>
        <dd>{{ component.resources?.reservation_memory || t('common.notSet') }}</dd>
      </div>
    </dl>
  </DetailInfoCard>

  <AppDialog
    :open="dialogOpen"
    :title="t('application.componentDetail.sections.resources')"
    width-class="w-[min(640px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form novalidate @submit.prevent="submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label for="component-res-limit-cpus" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.limitCpus') }}
          </label>
          <AppInput id="component-res-limit-cpus" v-model="draft.limit_cpus" type="text" />
        </div>
        <div>
          <label for="component-res-limit-memory" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.limitMemory') }}
          </label>
          <AppInput id="component-res-limit-memory" v-model="draft.limit_memory" type="text" />
        </div>
        <div>
          <label for="component-res-resv-cpus" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.reservationCpus') }}
          </label>
          <AppInput id="component-res-resv-cpus" v-model="draft.reservation_cpus" type="text" />
        </div>
        <div>
          <label for="component-res-resv-memory" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.reservationMemory') }}
          </label>
          <AppInput id="component-res-resv-memory" v-model="draft.reservation_memory" type="text" />
        </div>
      </div>
      <p v-if="submitError" class="app-field-error mt-4" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.save')"
        @cancel="closeDialog"
        @confirm="submit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import {
    componentFormFromResponse,
    componentResourcesRequestFromForm,
    emptyComponentForm,
  } from '../componentForm';

  const props = defineProps<{
    component: VersionComponentResp;
    projectId: string | null;
    versionId: string;
    editable: boolean;
    busy: boolean;
  }>();

  const emit = defineEmits<{
    saved: [component: VersionComponentResp];
    'update:busy': [busy: boolean];
  }>();

  const { t } = useI18n();
  const toast = useToast();

  const dialogOpen = ref(false);
  const saving = ref(false);
  const submitError = ref('');
  const draft = reactive({ ...emptyComponentForm().resources });

  const isBusy = computed(() => saving.value || props.busy);

  function openDialog() {
    if (isBusy.value) {
      return;
    }
    Object.assign(draft, componentFormFromResponse(props.component).resources);
    submitError.value = '';
    dialogOpen.value = true;
  }

  function closeDialog() {
    if (saving.value) {
      return;
    }
    dialogOpen.value = false;
    submitError.value = '';
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      closeDialog();
    }
  }

  async function submit() {
    if (isBusy.value) {
      return;
    }
    submitError.value = '';
    if (!props.projectId) {
      submitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await applicationApi.updateVersionComponentAdvanced(
        props.projectId,
        props.versionId,
        props.component.id,
        {
          resources: componentResourcesRequestFromForm(draft),
          tmpfs: props.component.tmpfs.map((row) => ({ ...row })),
          ulimits: props.component.ulimits.map((row) => ({ ...row })),
        }
      );
      emit('saved', updated);
      dialogOpen.value = false;
      toast.success(t('application.toast.updateSuccess'));
    } catch (error) {
      submitError.value =
        error instanceof Error ? error.message : t('application.toast.updateFailed');
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }

  watch(
    () => [props.projectId, props.versionId, props.component.id] as const,
    () => {
      dialogOpen.value = false;
      submitError.value = '';
    }
  );
</script>
