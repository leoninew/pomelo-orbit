<template>
  <form class="space-y-8" novalidate @submit.prevent="emit('submit')">
    <section class="space-y-4" aria-labelledby="initialization-gateway-control-plane">
      <h2 id="initialization-gateway-control-plane" class="app-detail-section-title">
        {{ t('gateway.sections.controlPlane') }}
      </h2>
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div class="space-y-1.5">
          <label class="app-field-label block" for="initialization-gateway-image">
            {{ t('gateway.fields.image') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="initialization-gateway-image"
            :model-value="form.initial_component_image"
            type="text"
            :disabled="operating"
            :class="errors.initial_component_image ? 'app-input-error' : ''"
            :aria-invalid="errors.initial_component_image ? 'true' : undefined"
            @input="
              emit(
                'update-field',
                'initial_component_image',
                ($event.target as HTMLInputElement).value
              )
            "
          />
          <p v-if="errors.initial_component_image" class="app-field-error" role="alert">
            {{ validationMessage('initial_component_image') }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="initialization-gateway-rest-api-url">
            {{ t('gateway.fields.restApiUrl') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="initialization-gateway-rest-api-url"
            :model-value="form.rest_api_url"
            type="url"
            :disabled="operating"
            :class="errors.rest_api_url ? 'app-input-error' : ''"
            :aria-invalid="errors.rest_api_url ? 'true' : undefined"
            @input="emit('update-field', 'rest_api_url', ($event.target as HTMLInputElement).value)"
          />
          <p v-if="errors.rest_api_url" class="app-field-error" role="alert">
            {{ validationMessage('rest_api_url') }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="initialization-gateway-rest-api-host-url">
            {{ t('gateway.fields.restApiHostUrl') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="initialization-gateway-rest-api-host-url"
            :model-value="form.rest_api_host_url"
            type="url"
            :disabled="operating"
            :class="errors.rest_api_host_url ? 'app-input-error' : ''"
            :aria-invalid="errors.rest_api_host_url ? 'true' : undefined"
            @input="
              emit('update-field', 'rest_api_host_url', ($event.target as HTMLInputElement).value)
            "
          />
          <p v-if="errors.rest_api_host_url" class="app-field-error" role="alert">
            {{ validationMessage('rest_api_host_url') }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="initialization-gateway-timeout">
            {{ t('gateway.fields.restReadyTimeout') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="initialization-gateway-timeout"
            :model-value="form.rest_ready_timeout_seconds"
            type="number"
            min="1"
            max="300"
            :disabled="operating"
            :class="errors.rest_ready_timeout_seconds ? 'app-input-error' : ''"
            :aria-invalid="errors.rest_ready_timeout_seconds ? 'true' : undefined"
            @input="
              emit(
                'update-field',
                'rest_ready_timeout_seconds',
                ($event.target as HTMLInputElement).value
              )
            "
          />
          <p v-if="errors.rest_ready_timeout_seconds" class="app-field-error" role="alert">
            {{ validationMessage('rest_ready_timeout_seconds') }}
          </p>
        </div>
        <div class="space-y-1.5 md:col-span-2">
          <label class="app-field-label block" for="initialization-gateway-internal-domain">
            {{ t('gateway.fields.internalDomain') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="initialization-gateway-internal-domain"
            :model-value="form.internal_domain"
            type="text"
            :disabled="operating"
            :class="errors.internal_domain ? 'app-input-error' : ''"
            :aria-invalid="errors.internal_domain ? 'true' : undefined"
            @input="
              emit('update-field', 'internal_domain', ($event.target as HTMLInputElement).value)
            "
          />
          <p v-if="errors.internal_domain" class="app-field-error" role="alert">
            {{ validationMessage('internal_domain') }}
          </p>
        </div>
        <div class="space-y-1.5 md:col-span-2">
          <label class="app-field-label block" for="initialization-gateway-external-domain">
            {{ t('gateway.fields.externalDomain') }}
          </label>
          <AppInput
            id="initialization-gateway-external-domain"
            :model-value="form.external_domain"
            type="text"
            :disabled="operating"
            :class="errors.external_domain ? 'app-input-error' : ''"
            :placeholder="t('gateway.placeholders.externalDomain')"
            :aria-invalid="errors.external_domain ? 'true' : undefined"
            @input="
              emit('update-field', 'external_domain', ($event.target as HTMLInputElement).value)
            "
          />
          <p v-if="errors.external_domain" class="app-field-error" role="alert">
            {{ validationMessage('external_domain') }}
          </p>
        </div>
      </div>
    </section>

    <section class="space-y-4" aria-labelledby="initialization-gateway-ingress">
      <h2 id="initialization-gateway-ingress" class="app-detail-section-title">
        {{ t('gateway.sections.ingressDefaults') }}
      </h2>
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div class="space-y-1.5">
          <label class="app-field-label block" for="initialization-gateway-entrypoint">
            {{ t('gateway.fields.defaultEntrypoint') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="initialization-gateway-entrypoint"
            :model-value="form.default_entrypoint"
            :options="entrypointOptions"
            reset-value="web"
            :disabled="operating"
            :invalid="Boolean(errors.default_entrypoint)"
            @update:model-value="emit('update-field', 'default_entrypoint', String($event))"
          />
          <p v-if="errors.default_entrypoint" class="app-field-error" role="alert">
            {{ validationMessage('default_entrypoint') }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="initialization-gateway-tls-mode">
            {{ t('gateway.fields.tlsMode') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="initialization-gateway-tls-mode"
            :model-value="form.tls_mode"
            :options="tlsModeOptions"
            reset-value="none"
            :disabled="operating"
            :invalid="Boolean(errors.tls_mode)"
            @update:model-value="emit('update-field', 'tls_mode', String($event))"
          />
          <p v-if="errors.tls_mode" class="app-field-error" role="alert">
            {{ validationMessage('tls_mode') }}
          </p>
        </div>
      </div>
    </section>

    <section class="space-y-4" aria-labelledby="initialization-gateway-certificates">
      <h2 id="initialization-gateway-certificates" class="app-detail-section-title">
        {{ t('gateway.sections.routeCertificates') }}
      </h2>
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div class="space-y-1.5">
          <label class="app-field-label block" for="initialization-gateway-acme-profile">
            {{ t('gateway.fields.acmeProfile') }}
          </label>
          <SelectControl
            id="initialization-gateway-acme-profile"
            :model-value="acmeProfileValue"
            :options="acmeProfileOptions"
            :reset-value="NO_ACME_PROFILE_VALUE"
            :disabled="operating"
            :invalid="Boolean(errors.acme_profile)"
            @update:model-value="emit('acme-profile-change', String($event))"
          />
          <p v-if="errors.acme_profile" class="app-field-error" role="alert">
            {{ validationMessage('acme_profile') }}
          </p>
        </div>
        <div v-if="form.acme_profile" class="space-y-1.5">
          <label class="app-field-label block" for="initialization-gateway-acme-email">
            {{ t('gateway.fields.acmeEmail') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="initialization-gateway-acme-email"
            :model-value="form.acme_email"
            type="email"
            :disabled="operating"
            :class="errors.acme_email ? 'app-input-error' : ''"
            :aria-invalid="errors.acme_email ? 'true' : undefined"
            @input="emit('update-field', 'acme_email', ($event.target as HTMLInputElement).value)"
          />
          <p v-if="errors.acme_email" class="app-field-error" role="alert">
            {{ validationMessage('acme_email') }}
          </p>
        </div>
        <div v-if="usesDNSProfile(form.acme_profile)" class="space-y-1.5 md:col-span-2">
          <label class="app-field-label block" for="initialization-gateway-dns-token">
            {{ t('gateway.fields.dnsApiToken') }}
            <span v-if="!hasDefaultDnsApiToken" class="text-destructive">*</span>
          </label>
          <AppInput
            id="initialization-gateway-dns-token"
            :model-value="form.dns_api_token"
            type="password"
            autocomplete="new-password"
            spellcheck="false"
            :placeholder="
              hasDefaultDnsApiToken
                ? t('gateway.placeholders.dnsApiTokenDefaultConfigured')
                : undefined
            "
            :disabled="operating"
            :class="errors.dns_api_token ? 'app-input-error' : ''"
            :aria-invalid="errors.dns_api_token ? 'true' : undefined"
            @input="
              emit('update-field', 'dns_api_token', ($event.target as HTMLInputElement).value)
            "
          />
          <p v-if="errors.dns_api_token" class="app-field-error" role="alert">
            {{ validationMessage('dns_api_token') }}
          </p>
          <p class="text-sm text-muted-foreground">
            {{ t('gateway.hints.dnsApiTokenSavedToProject') }}
          </p>
        </div>
      </div>
    </section>

    <hr class="border-border" />
    <p v-if="submitError" class="app-field-error" role="alert">
      {{ submitError }}
    </p>

    <div class="flex flex-wrap items-center justify-between gap-3">
      <button type="button" class="app-button" :disabled="operating" @click="emit('back')">
        <ChevronLeft class="size-4" aria-hidden="true" />
        {{ t('common.back') }}
      </button>
      <button
        v-if="showContinueCi"
        type="button"
        class="app-button"
        :disabled="operating"
        @click="emit('continue-ci')"
      >
        {{ t('project.initialization.continueCI') }}
      </button>
      <button type="submit" class="app-button-primary" :disabled="operating" :aria-busy="creating">
        <LoaderCircle v-if="creating" class="size-4 animate-spin" aria-hidden="true" />
        {{
          creating
            ? t('project.initialization.creating')
            : t('project.initialization.createGateway')
        }}
        <ArrowRight v-if="!creating" class="size-4" aria-hidden="true" />
      </button>
    </div>
  </form>
</template>

<script setup lang="ts">
  import { ArrowRight, ChevronLeft, LoaderCircle } from '@lucide/vue';
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import {
    acmeProfileSelectValue,
    buildGatewayAcmeProfileOptions,
    GATEWAY_ENTRYPOINT_OPTIONS,
    GATEWAY_TLS_MODE_OPTIONS,
    NO_ACME_PROFILE_VALUE,
    usesDNSProfile,
    type GatewayConfigForm,
    type GatewayConfigFormErrors,
  } from '@/components/gateway/gatewayConfigForm';
  import AppInput from '@/components/ui/AppInput.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';

  const props = defineProps<{
    form: GatewayConfigForm;
    errors: GatewayConfigFormErrors;
    hasDefaultDnsApiToken: boolean;
    operating: boolean;
    creating: boolean;
    submitError: string;
    showContinueCi: boolean;
  }>();

  const emit = defineEmits<{
    'update-field': [field: keyof GatewayConfigForm, value: string];
    'acme-profile-change': [value: string];
    back: [];
    'continue-ci': [];
    submit: [];
  }>();

  const { t } = useI18n();
  const entrypointOptions = GATEWAY_ENTRYPOINT_OPTIONS;
  const tlsModeOptions = GATEWAY_TLS_MODE_OPTIONS;
  const acmeProfileOptions = computed(() => buildGatewayAcmeProfileOptions(t));
  const acmeProfileValue = computed(() => acmeProfileSelectValue(props.form.acme_profile));

  function validationMessage(field: string): string {
    return t(`gateway.validation.${props.errors[field]}`);
  }
</script>
