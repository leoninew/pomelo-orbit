<template>
  <AppDialog
    :open="open"
    :title="isEditing ? t('dns.editTitle') : t('dns.createTitle')"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="handleSubmit">
      <div class="space-y-1.5">
        <label :for="typeId" class="app-field-label block">
          {{ t('dns.type') }}
          <span v-if="!isEditing" class="text-destructive" aria-hidden="true">*</span>
        </label>
        <AppInput
          v-if="isEditing"
          :id="typeId"
          :model-value="form.type"
          readonly
          :clearable="false"
        />
        <SelectControl
          v-else
          :id="typeId"
          :model-value="form.type"
          :options="['A', 'CNAME']"
          reset-value="A"
          aria-required="true"
          :disabled="busy"
          @update:model-value="handleTypeChange"
        />
      </div>

      <div class="space-y-1.5">
        <label :for="nameId" class="app-field-label block">
          {{ t('dns.name') }}
          <span v-if="!isEditing" class="text-destructive" aria-hidden="true">*</span>
        </label>
        <AppInput
          v-if="isEditing"
          :id="nameId"
          :model-value="form.name"
          readonly
          :clearable="false"
        />
        <AppInput
          v-else
          :id="nameId"
          v-model="form.name"
          required
          aria-required="true"
          :disabled="busy"
          :placeholder="t('dns.namePlaceholder')"
          :class="errors.name ? 'app-input-error' : ''"
          :aria-invalid="errors.name ? 'true' : undefined"
          :aria-describedby="errors.name ? nameErrorId : undefined"
          @input="delete errors.name"
        />
        <p v-if="!isEditing && errors.name" :id="nameErrorId" class="app-field-error" role="alert">
          {{ t(`dns.${errors.name}`) }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label :for="contentId" class="app-field-label block">
          {{ t('dns.address') }}
          <span class="text-destructive" aria-hidden="true">*</span>
        </label>
        <AppInput
          :id="contentId"
          v-model="form.content"
          required
          aria-required="true"
          :disabled="busy"
          :placeholder="form.type === 'CNAME' ? 'target.example.com' : '192.0.2.1'"
          :class="errors.content ? 'app-input-error' : ''"
          :aria-invalid="errors.content ? 'true' : undefined"
          :aria-describedby="errors.content ? contentErrorId : undefined"
          @input="delete errors.content"
        />
        <p v-if="errors.content" :id="contentErrorId" class="app-field-error" role="alert">
          {{ t(`dns.${errors.content}`) }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label :for="ttlId" class="app-field-label block">
          {{ t('dns.ttl') }}
          <span class="text-destructive" aria-hidden="true">*</span>
        </label>
        <AppInput
          :id="ttlId"
          v-model="form.ttl"
          inputmode="numeric"
          :required="!form.proxied"
          :aria-required="!form.proxied ? 'true' : undefined"
          :disabled="busy || form.proxied"
          :class="errors.ttl ? 'app-input-error' : ''"
          :aria-invalid="errors.ttl ? 'true' : undefined"
          :aria-describedby="errors.ttl ? `${ttlErrorId} ${ttlHintId}` : ttlHintId"
          @input="delete errors.ttl"
        />
        <p v-if="errors.ttl" :id="ttlErrorId" class="app-field-error" role="alert">
          {{ t(`dns.${errors.ttl}`) }}
        </p>
        <p :id="ttlHintId" class="app-field-hint">
          {{ t(form.proxied ? 'dns.proxiedTTLHint' : 'dns.ttlHint') }}
        </p>
      </div>

      <label class="flex items-center gap-2 text-sm">
        <input
          v-model="form.proxied"
          type="checkbox"
          class="app-checkbox"
          :disabled="busy || (isEditing && !record?.proxiable)"
          @change="handleProxyChange"
        />
        {{ t('dns.enableProxy') }}
      </label>

      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>

    <template #footer>
      <AppDialogActions
        :busy="busy"
        :confirm-label="isEditing ? t('common.save') : t('common.create')"
        @cancel="handleOpenChange(false)"
        @confirm="handleSubmit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, useId, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import type { RecordCreateReq, RecordResp, RecordUpdateReq } from '@/gen/proto/orbit/v1/dns/dns';
  import {
    validateDNSCreateForm,
    validateDNSRecordForm,
    type DNSRecordErrors,
    type DNSRecordForm,
  } from '../dnsRecordForm';

  export type DNSRecordFormSubmitPayload =
    | { mode: 'create'; data: RecordCreateReq }
    | { mode: 'edit'; recordId: string; data: RecordUpdateReq };

  const props = defineProps<{
    open: boolean;
    mode: 'create' | 'edit';
    initialType?: 'A' | 'CNAME';
    record?: RecordResp | null;
    busy: boolean;
    submitError?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: DNSRecordFormSubmitPayload];
  }>();

  const { t } = useI18n();
  const baseId = useId();
  const typeId = `${baseId}-type`;
  const nameId = `${baseId}-name`;
  const nameErrorId = `${baseId}-name-error`;
  const contentId = `${baseId}-content`;
  const contentErrorId = `${baseId}-content-error`;
  const ttlId = `${baseId}-ttl`;
  const ttlErrorId = `${baseId}-ttl-error`;
  const ttlHintId = `${baseId}-ttl-hint`;

  const isEditing = computed(() => props.mode === 'edit');
  const form = reactive<DNSRecordForm & { name: string; type: string }>({
    name: '',
    type: 'A',
    content: '',
    ttl: '1',
    proxied: false,
  });
  const errors = ref<DNSRecordErrors>({});

  function clearState() {
    Object.assign(form, { name: '', type: 'A', content: '', ttl: '1', proxied: false });
    errors.value = {};
  }

  function initForm() {
    errors.value = {};
    if (props.mode === 'edit' && props.record) {
      Object.assign(form, {
        name: props.record.name,
        type: props.record.type,
        content: props.record.content,
        ttl: String(props.record.ttl),
        proxied: Boolean(props.record.proxied),
      });
      return;
    }
    Object.assign(form, {
      name: '',
      type: props.initialType === 'CNAME' ? 'CNAME' : 'A',
      content: '',
      ttl: '1',
      proxied: false,
    });
  }

  function handleTypeChange(value: string | number | null | undefined) {
    if (value === 'A' || value === 'CNAME') {
      form.type = value;
    }
  }

  function handleProxyChange() {
    if (form.proxied) {
      form.ttl = '1';
    }
    delete errors.value.ttl;
  }

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && props.busy) {
      return;
    }
    if (!nextOpen) {
      clearState();
    }
    emit('update:open', nextOpen);
  }

  function handleSubmit() {
    if (props.busy) {
      return;
    }
    errors.value = isEditing.value ? validateDNSRecordForm(form) : validateDNSCreateForm(form);
    if (Object.keys(errors.value).length > 0) {
      return;
    }
    const proxied = Boolean(form.proxied);
    const ttl = proxied ? 1 : Number(form.ttl.trim());
    if (isEditing.value) {
      if (!props.record) {
        return;
      }
      emit('submit', {
        mode: 'edit',
        recordId: props.record.id,
        data: {
          content: form.content.trim(),
          ttl,
          proxied,
        },
      });
      return;
    }
    emit('submit', {
      mode: 'create',
      data: {
        name: form.name.trim(),
        type: form.type,
        content: form.content.trim(),
        ttl,
        proxied,
      },
    });
  }

  watch(
    () => [props.open, props.mode, props.record?.id, props.initialType] as const,
    ([open]) => {
      if (open) {
        initForm();
      } else {
        clearState();
      }
    },
    { immediate: true }
  );
</script>
