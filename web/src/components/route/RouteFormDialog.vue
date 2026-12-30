<template>
  <AppDialog
    :open="open"
    :title="dialog.isEdit ? t('route.editRoute') : t('route.addRoute')"
    width-class="w-[min(640px,calc(100vw-32px))]"
    @update:open="dialog.handleOpenChange"
  >
    <AppLoadingState v-if="dialog.loading" size="compact" />
    <p v-else-if="dialog.loadError" class="app-field-error" role="alert">{{ dialog.loadError }}</p>
    <form v-else class="space-y-4" novalidate @submit.prevent="dialog.submit('saveAndSync')">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />

      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-1.5">
          <label for="route-form-name" class="app-field-label block">
            {{ t('route.fields.name') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="route-form-name"
            v-model="dialog.form.name"
            type="text"
            maxlength="32"
            :class="dialog.errors.name ? 'app-input-error' : ''"
            :placeholder="t('route.hints.name')"
            :disabled="dialog.saving"
            :aria-invalid="dialog.errors.name ? 'true' : undefined"
            :aria-describedby="dialog.errors.name ? 'route-form-name-error' : undefined"
            @input="dialog.handleCodeInput(($event.target as HTMLInputElement).value)"
          />
          <p
            v-if="dialog.errors.name"
            id="route-form-name-error"
            class="app-field-error"
            role="alert"
          >
            {{ dialog.errors.name }}
          </p>
        </div>

        <div class="space-y-1.5">
          <label for="route-form-protocol" class="app-field-label block">
            {{ t('route.fields.protocol') }}
          </label>
          <SelectControl
            id="route-form-protocol"
            :model-value="dialog.form.protocol"
            :options="dialog.protocolOptions"
            :disabled="dialog.saving"
            @update:model-value="dialog.updateProtocol"
          />
        </div>
      </div>

      <div class="grid gap-4 sm:grid-cols-2">
        <div
          class="space-y-1.5"
          :class="dialog.form.protocol === 'tcp' ? 'sm:col-span-2' : undefined"
        >
          <label for="route-form-domain" class="app-field-label block">
            {{ t('route.fields.domain') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="route-form-domain"
            v-model="dialog.form.domain"
            type="text"
            placeholder="example.com"
            :class="dialog.errors.domain ? 'app-input-error' : ''"
            :disabled="dialog.saving"
            :aria-invalid="dialog.errors.domain ? 'true' : undefined"
            :aria-describedby="dialog.errors.domain ? 'route-form-domain-error' : undefined"
            @input="dialog.clearError('domain')"
          />
          <p
            v-if="dialog.errors.domain"
            id="route-form-domain-error"
            class="app-field-error"
            role="alert"
          >
            {{ dialog.errors.domain }}
          </p>
        </div>

        <div v-if="dialog.form.protocol === 'http'" class="space-y-1.5">
          <label for="route-form-path-prefix" class="app-field-label block">
            {{ t('route.fields.pathPrefix') }}
          </label>
          <AppInput
            id="route-form-path-prefix"
            v-model="dialog.form.path_prefix"
            type="text"
            :placeholder="t('route.hints.pathPrefix')"
            :disabled="dialog.saving"
          />
          <div class="pt-1">
            <AppTooltip :content="t('route.hints.stripPrefix')">
              <label
                class="inline-flex items-center gap-2"
                :class="dialog.canStripPrefix ? 'cursor-pointer' : 'cursor-not-allowed'"
              >
                <input
                  id="route-form-strip-prefix"
                  v-model="dialog.form.strip_prefix"
                  type="checkbox"
                  class="app-checkbox"
                  :disabled="dialog.saving || !dialog.canStripPrefix"
                />
                <span
                  class="text-sm"
                  :class="dialog.canStripPrefix ? 'text-foreground' : 'text-muted-foreground'"
                >
                  {{ t('route.fields.stripPrefix') }}
                </span>
                <Info class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
              </label>
            </AppTooltip>
          </div>
        </div>
      </div>

      <RouteManagedTargetSelect
        v-if="dialog.form.protocol === 'tcp' || !dialog.form.custom_target"
        :protocol="dialog.form.protocol"
        :services="dialog.targetServices"
        :service-id="dialog.form.service_id"
        :component-name="dialog.form.component_name"
        :endpoint-protocol="dialog.form.endpoint_protocol"
        :endpoint-container-port="dialog.form.endpoint_container_port"
        :listen-port="dialog.form.protocol === 'tcp' ? dialog.form.listen_port : undefined"
        :service-error="dialog.errors.service_id"
        :component-error="dialog.errors.component_name"
        :endpoint-error="dialog.errors.endpoint_protocol || dialog.errors.endpoint_container_port"
        :listen-port-error="dialog.form.protocol === 'tcp' ? dialog.errors.listen_port : ''"
        :disabled="dialog.saving"
        @update:service-id="
          dialog.form.service_id = $event;
          dialog.clearManagedTargetErrors();
        "
        @update:component-name="
          dialog.form.component_name = $event;
          dialog.clearError('component_name');
        "
        @update:endpoint-protocol="
          dialog.form.endpoint_protocol = $event;
          dialog.clearError('endpoint_protocol');
        "
        @update:endpoint-container-port="
          dialog.form.endpoint_container_port = $event;
          dialog.clearError('endpoint_container_port');
        "
        @update:listen-port="dialog.handleListenPortUpdate"
      />

      <template v-if="dialog.form.protocol === 'http'">
        <label class="flex cursor-pointer items-center gap-3">
          <AppSwitch
            :model-value="dialog.form.custom_target"
            :disabled="dialog.saving"
            :aria-label="t('route.advancedCustomTarget')"
            @update:model-value="dialog.setCustomTarget"
          />
          <span class="text-sm text-foreground">{{ t('route.advancedCustomTarget') }}</span>
        </label>

        <div v-if="dialog.form.custom_target" class="space-y-1.5">
          <label for="route-form-target-url" class="app-field-label block">
            {{ t('route.fields.targetUrl') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="route-form-target-url"
            v-model="dialog.form.target_url"
            type="text"
            :class="dialog.errors.target_url ? 'app-input-error' : ''"
            :placeholder="t('route.hints.targetUrl')"
            :disabled="dialog.saving"
            :aria-invalid="dialog.errors.target_url ? 'true' : undefined"
            :aria-describedby="dialog.errors.target_url ? 'route-form-target-url-error' : undefined"
            @input="dialog.clearError('target_url')"
          />
          <p
            v-if="dialog.errors.target_url"
            id="route-form-target-url-error"
            class="app-field-error"
            role="alert"
          >
            {{ dialog.errors.target_url }}
          </p>
        </div>

        <RouteFormHttpsSection
          :https-mode="dialog.form.https_mode"
          :https-options="dialog.httpsOptions"
          :https-mode-error="dialog.errors.https_mode"
          :acme-hint="dialog.acmeHint"
          :pem-file-name="dialog.pemFileName"
          :pem-content-error="dialog.errors.pem_content"
          :is-edit="dialog.isEdit"
          :original-https-mode="dialog.originalHttpsMode"
          :show-manual-domain-changed-warning="dialog.showManualDomainChangedWarning"
          :show-mkcert-domain-changed-hint="dialog.showMkcertDomainChangedHint"
          :can-regenerate-mkcert="dialog.canRegenerateMkcert"
          :regenerate-cert="dialog.form.regenerate_cert"
          :show-cert-summary="dialog.showCertSummary"
          :cert-summary="route?.cert_summary"
          :disabled="dialog.saving"
          @update:https-mode="dialog.updateHttpsMode"
          @update:regenerate-cert="dialog.form.regenerate_cert = $event"
          @select-file="dialog.selectFile"
        />
      </template>

      <div class="border-t border-border pt-4">
        <label class="flex cursor-pointer items-center gap-3">
          <AppSwitch
            :model-value="dialog.form.enabled"
            :disabled="dialog.saving"
            @update:model-value="dialog.form.enabled = $event"
          />
          <span class="text-sm text-foreground">{{ t('route.fields.enabledOnSave') }}</span>
        </label>
      </div>

      <p v-if="dialog.submitError" class="app-field-error" role="alert">
        {{ dialog.submitError }}
      </p>
    </form>

    <template #footer>
      <RouteFormFooter
        :saving="dialog.saving"
        :disabled="dialog.saving || dialog.loading || Boolean(dialog.loadError)"
        :submit-action="dialog.submitAction"
        @cancel="dialog.close"
        @save="dialog.submit('save')"
        @sync="dialog.submit('saveAndSync')"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { Info } from '@lucide/vue';
  import { reactive } from 'vue';
  import { useI18n } from 'vue-i18n';
  import RouteFormFooter from '@/components/route/RouteFormFooter.vue';
  import RouteFormHttpsSection from '@/components/route/RouteFormHttpsSection.vue';
  import RouteManagedTargetSelect from '@/components/route/RouteManagedTargetSelect.vue';
  import { useRouteFormDialog } from '@/components/route/useRouteFormDialog';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppSwitch from '@/components/ui/AppSwitch.vue';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { RouteResp } from '@/gen/proto/orbit/v1/route/route';
  import { useProjectStore } from '@/stores/project';

  const props = defineProps<{
    open: boolean;
    route?: RouteResp;
  }>();

  const emit = defineEmits<{
    'update:open': [open: boolean];
    saved: [route: RouteResp, action: 'save' | 'saveAndSync'];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();

  const dialog = reactive(
    useRouteFormDialog({
      open: () => props.open,
      route: () => props.route,
      projectStore,
      t,
      toast,
      onUpdateOpen: (open) => emit('update:open', open),
      onSaved: (route, action) => emit('saved', route, action),
    })
  );
</script>
