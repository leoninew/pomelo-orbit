<template>
  <AppDialog
    :open="open"
    :title="t('service.componentDetail.endpointEditor.title')"
    width-class="w-[min(640px,calc(100vw-32px))]"
    @update:open="emit('update:open', $event)"
  >
    <form v-if="endpoint" novalidate @submit.prevent="confirm">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.protocol') }}
          </label>
          <AppInput
            :model-value="endpoint.protocol"
            :aria-label="t('application.componentDetail.fields.protocol')"
            readonly
          />
        </div>
        <div>
          <label class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.containerPort') }}
          </label>
          <AppInput
            :model-value="endpoint.container_port"
            :aria-label="t('application.componentDetail.fields.containerPort')"
            readonly
          />
        </div>
        <div>
          <label for="service-endpoint-mode" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.endpointMode') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="service-endpoint-mode"
            v-model="draft.mode"
            :invalid="Boolean(errors.mode)"
            :aria-invalid="errors.mode ? 'true' : undefined"
            :aria-describedby="errors.mode ? 'service-endpoint-mode-error' : undefined"
            :options="endpointModeValues(endpoint.protocol)"
            @update:model-value="handleModeChange"
          />
          <p
            v-if="errors.mode"
            id="service-endpoint-mode-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.mode) }}
          </p>
        </div>
        <div v-if="requiresListenPort">
          <label for="service-endpoint-listen-port" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.listenPort') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="service-endpoint-listen-port"
            v-model="draft.listen_port"
            :class="errors.listen_port ? 'app-input-error' : ''"
            inputmode="numeric"
            type="text"
            :aria-invalid="errors.listen_port ? 'true' : undefined"
            :aria-describedby="
              errors.listen_port ? 'service-endpoint-listen-port-error' : undefined
            "
            @input="errors.listen_port = ''"
          />
          <p
            v-if="errors.listen_port"
            id="service-endpoint-listen-port-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.listen_port) }}
          </p>
        </div>
        <div v-if="requiresListenPort">
          <label for="service-endpoint-bind-address" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.bindAddress') }}
          </label>
          <AppInput id="service-endpoint-bind-address" v-model="draft.bind_address" type="text" />
        </div>
        <div v-if="usesGateway">
          <label for="service-endpoint-entrypoint" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.entrypoint') }}
          </label>
          <AppInput id="service-endpoint-entrypoint" v-model="draft.entrypoint" type="text" />
        </div>
        <div v-if="usesGateway" class="sm:col-span-2">
          <label for="service-endpoint-path-prefix" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.pathPrefix') }}
          </label>
          <AppInput id="service-endpoint-path-prefix" v-model="draft.path_prefix" type="text" />
        </div>
      </div>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="busy"
        :confirm-label="t('common.save')"
        @cancel="emit('update:open', false)"
        @confirm="confirm"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import {
    emptyEndpointValues,
    endpointModeValues,
    endpointRequiresListenPort,
    endpointUsesGateway,
    normalizeEndpointValues,
    validateEndpointValues,
    type EndpointDialogErrors,
    type EndpointRow,
    type EndpointValues,
  } from '../serviceComponentOverlay';

  const props = defineProps<{
    open: boolean;
    endpoint: EndpointRow | undefined;
    busy: boolean;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    confirm: [value: EndpointValues];
  }>();

  const { t } = useI18n();
  const draft = ref<EndpointValues>(emptyEndpointValues());
  const errors = reactive<EndpointDialogErrors>({ mode: '', listen_port: '' });

  const requiresListenPort = computed(() => endpointRequiresListenPort(draft.value.mode));
  const usesGateway = computed(() =>
    props.endpoint ? endpointUsesGateway(props.endpoint.protocol, draft.value.mode) : false
  );

  watch(
    () => [props.open, props.endpoint] as const,
    ([open, endpoint]) => {
      errors.mode = '';
      errors.listen_port = '';
      draft.value =
        open && endpoint
          ? normalizeEndpointValues(endpoint.protocol, endpoint.value)
          : emptyEndpointValues();
    },
    { immediate: true }
  );

  function handleModeChange() {
    if (!props.endpoint) {
      return;
    }
    draft.value = normalizeEndpointValues(props.endpoint.protocol, draft.value);
    errors.mode = '';
    errors.listen_port = '';
  }

  function confirm() {
    if (!props.endpoint || props.busy) {
      return;
    }
    const nextErrors = validateEndpointValues(props.endpoint.protocol, draft.value);
    errors.mode = nextErrors.mode;
    errors.listen_port = nextErrors.listen_port;
    if (errors.mode || errors.listen_port) {
      return;
    }
    emit('confirm', { ...draft.value });
  }
</script>
