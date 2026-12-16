<template>
  <DetailInfoCard :title="t('application.componentDetail.sections.ports')">
    <template #actions>
      <button v-if="editable" class="app-button-primary" :disabled="busy" @click="openDialog()">
        <Plus class="size-4" />
        {{ t('common.add') }}
      </button>
    </template>

    <AppEmptyState v-if="rows.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table min-w-[760px]">
        <thead>
          <tr>
            <th>{{ t('application.componentDetail.fields.protocol') }}</th>
            <th>{{ t('application.componentDetail.fields.endpointMode') }}</th>
            <th>{{ t('application.componentDetail.fields.hostPort') }}</th>
            <th>{{ t('application.componentDetail.fields.containerPort') }}</th>
            <th class="w-32">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, index) in rows" :key="`port-${index}`">
            <td class="text-foreground">{{ row.protocol || 'tcp' }}</td>
            <td class="text-foreground">{{ row.mode || 'host' }}</td>
            <td class="text-foreground">{{ row.host_port || '-' }}</td>
            <td class="text-foreground">{{ row.container_port }}</td>
            <td class="app-table-actions w-32">
              <div v-if="editable" class="flex items-center gap-3">
                <button class="app-link" :disabled="busy" @click="openDialog(index)">
                  {{ t('common.edit') }}
                </button>
                <button class="app-link-danger" :disabled="busy" @click="removeRow(index)">
                  {{ t('common.delete') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </DetailInfoCard>

  <AppDialog
    :open="dialogOpen"
    :title="t('application.versionDetail.dialog.componentPorts')"
    width-class="w-[min(640px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form novalidate @submit.prevent="submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label for="component-port-protocol" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.protocol') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="component-port-protocol"
            v-model="draft.protocol"
            :invalid="Boolean(errors.protocol)"
            :aria-invalid="errors.protocol ? 'true' : undefined"
            :aria-describedby="errors.protocol ? 'component-port-protocol-error' : undefined"
            :options="endpointProtocolValues"
            @update:model-value="normalizeMode"
          />
          <p
            v-if="errors.protocol"
            id="component-port-protocol-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.protocol) }}
          </p>
        </div>
        <div>
          <label for="component-port-mode" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.endpointMode') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="component-port-mode"
            v-model="draft.mode"
            :invalid="Boolean(errors.endpoint_mode)"
            :aria-invalid="errors.endpoint_mode ? 'true' : undefined"
            :aria-describedby="errors.endpoint_mode ? 'component-port-mode-error' : undefined"
            :options="endpointModeValues(draft.protocol)"
            @update:model-value="normalizeMode"
          />
          <p
            v-if="errors.endpoint_mode"
            id="component-port-mode-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.endpoint_mode) }}
          </p>
        </div>
        <div v-if="requiresListenPort">
          <label for="component-port-host" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.hostPort') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-port-host"
            v-model="draft.host_port"
            :class="errors.host_port ? 'app-input-error' : ''"
            :placeholder="t('application.componentDetail.fields.hostPort')"
            inputmode="numeric"
            type="text"
            :aria-invalid="errors.host_port ? 'true' : undefined"
            :aria-describedby="errors.host_port ? 'component-port-host-error' : undefined"
            @input="errors.host_port = ''"
          />
          <p
            v-if="errors.host_port"
            id="component-port-host-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.host_port) }}
          </p>
        </div>
        <div>
          <label for="component-port-container" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.containerPort') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-port-container"
            v-model="draft.container_port"
            :class="errors.container_port ? 'app-input-error' : ''"
            :placeholder="t('application.componentDetail.fields.containerPort')"
            inputmode="numeric"
            type="text"
            :aria-invalid="errors.container_port ? 'true' : undefined"
            :aria-describedby="errors.container_port ? 'component-port-container-error' : undefined"
            @input="errors.container_port = ''"
          />
          <p
            v-if="errors.container_port"
            id="component-port-container-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.container_port) }}
          </p>
        </div>
      </div>
      <div class="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div v-if="requiresListenPort">
          <label for="component-port-bind-address" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.bindAddress') }}
          </label>
          <AppInput id="component-port-bind-address" v-model="draft.bind_address" type="text" />
        </div>
        <div v-if="usesGateway">
          <label for="component-port-entrypoint" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.entrypoint') }}
          </label>
          <AppInput id="component-port-entrypoint" v-model="draft.entrypoint" type="text" />
        </div>
        <div v-if="usesGateway" class="sm:col-span-2">
          <label for="component-port-path-prefix" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.pathPrefix') }}
          </label>
          <AppInput id="component-port-path-prefix" v-model="draft.path_prefix" type="text" />
        </div>
      </div>
      <p v-if="submitError" class="app-field-error mt-3" role="alert">{{ submitError }}</p>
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
  import { Plus } from '@lucide/vue';
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import {
    componentEndpointsRequestFromForm,
    componentFormErrorMessage,
    componentFormFromResponse,
    emptyPortRow,
    endpointModeValues,
    endpointProtocolValues,
    endpointRequiresListenPort,
    endpointUsesGateway,
    validatePortRow,
    type PortFieldErrors,
    type PortRow,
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
  const editingIndex = ref<number | null>(null);
  const saving = ref(false);
  const submitError = ref('');
  const draft = reactive<PortRow>(emptyPortRow());
  const errors = reactive<PortFieldErrors>({
    protocol: '',
    endpoint_mode: '',
    host_port: '',
    container_port: '',
  });

  const isBusy = computed(() => saving.value || props.busy);
  const rows = computed(() => componentFormFromResponse(props.component).ports);
  const requiresListenPort = computed(() => endpointRequiresListenPort(draft.mode || 'host'));
  const usesGateway = computed(() => endpointUsesGateway(draft.protocol, draft.mode));

  function resetErrors() {
    Object.assign(errors, {
      protocol: '',
      endpoint_mode: '',
      host_port: '',
      container_port: '',
    });
    submitError.value = '';
  }

  function normalizeMode() {
    if (!endpointModeValues(draft.protocol).includes(draft.mode || '')) {
      draft.mode = 'internal';
    }
    if (!requiresListenPort.value) {
      draft.host_port = '';
      draft.bind_address = '';
    }
    if (!usesGateway.value) {
      draft.entrypoint = '';
      draft.path_prefix = '';
    }
    errors.protocol = '';
    errors.endpoint_mode = '';
    errors.host_port = '';
  }

  function openDialog(index?: number) {
    if (isBusy.value) {
      return;
    }
    editingIndex.value = index ?? null;
    Object.assign(draft, index === undefined ? emptyPortRow() : rows.value[index]);
    resetErrors();
    dialogOpen.value = true;
  }

  function closeDialog() {
    if (saving.value) {
      return;
    }
    dialogOpen.value = false;
    editingIndex.value = null;
    resetErrors();
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      closeDialog();
    }
  }

  async function persist(nextRows: PortRow[], onDialog: boolean) {
    const result = componentEndpointsRequestFromForm({ ports: nextRows });
    if (!result.valid) {
      const message = componentFormErrorMessage(t, result.error);
      if (onDialog) {
        submitError.value = message;
      } else {
        toast.error(message);
      }
      return false;
    }
    if (!props.projectId) {
      const message = t('application.toast.selectProjectRequired');
      if (onDialog) {
        submitError.value = message;
      } else {
        toast.error(message);
      }
      return false;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await applicationApi.updateVersionComponentEndpoints(
        props.projectId,
        props.versionId,
        props.component.id,
        result.value
      );
      emit('saved', updated);
      toast.success(t('application.toast.updateSuccess'));
      return true;
    } catch (error) {
      const message = error instanceof Error ? error.message : t('application.toast.updateFailed');
      if (onDialog) {
        submitError.value = message;
      } else {
        toast.error(message);
      }
      return false;
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }

  async function submit() {
    if (isBusy.value) {
      return;
    }
    submitError.value = '';
    Object.assign(errors, validatePortRow(draft));
    if (errors.protocol || errors.endpoint_mode || errors.host_port || errors.container_port) {
      return;
    }
    const nextRows = rows.value.map((row) => ({ ...row }));
    if (editingIndex.value === null) {
      nextRows.push({ ...draft });
    } else if (nextRows[editingIndex.value]) {
      nextRows[editingIndex.value] = { ...draft };
    } else {
      return;
    }
    if (await persist(nextRows, true)) {
      dialogOpen.value = false;
      editingIndex.value = null;
    }
  }

  async function removeRow(index: number) {
    if (isBusy.value) {
      return;
    }
    await persist(
      rows.value.filter((_, rowIndex) => rowIndex !== index),
      false
    );
  }

  watch(
    () => [props.projectId, props.versionId, props.component.id] as const,
    () => {
      dialogOpen.value = false;
      editingIndex.value = null;
      resetErrors();
    }
  );
</script>
