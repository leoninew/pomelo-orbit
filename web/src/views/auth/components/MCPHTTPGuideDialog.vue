<template>
  <AppDialog
    v-model:open="openModel"
    :title="t('mcpAccessTokens.httpGuide.dialogTitle')"
    :description="t('mcpAccessTokens.httpGuide.dialogDescription')"
    width-class="w-[min(640px,calc(100vw-32px))]"
  >
    <AppLoadingState v-if="loading" size="section" aria-live="polite" />
    <div v-else-if="loadError" class="flex flex-col items-center gap-3 py-8 text-center">
      <p class="app-field-error" role="alert">{{ loadError }}</p>
      <button type="button" class="app-button" :disabled="loading" @click="loadConfig">
        {{ t('common.retry') }}
      </button>
    </div>
    <div v-else-if="config" class="space-y-5">
      <div class="flex items-center justify-between gap-3 border-b border-border pb-3">
        <span class="app-field-label font-medium">
          {{ t('mcpAccessTokens.httpGuide.statusLabel') }}
        </span>
        <AppBadge variant="status" :tone="config.enabled ? 'success' : 'default'">
          {{
            config.enabled
              ? t('mcpAccessTokens.httpGuide.statusEnabled')
              : t('mcpAccessTokens.httpGuide.statusDisabled')
          }}
        </AppBadge>
      </div>

      <div
        v-if="!config.enabled"
        class="space-y-2 rounded-md border border-border bg-muted/40 p-3.5 text-sm leading-relaxed text-foreground"
        role="note"
      >
        <p class="font-medium">{{ t('mcpAccessTokens.httpGuide.disabledTitle') }}</p>
        <p class="text-muted-foreground">
          {{ t('mcpAccessTokens.httpGuide.disabledDescription') }}
        </p>
        <pre
          class="app-code-content overflow-x-auto whitespace-pre-wrap break-all rounded-md border border-border bg-background p-2.5 text-foreground"
        >
POMELO_ORBIT_MCP__HTTP__ENABLED=true</pre>
      </div>

      <template v-else>
        <div class="space-y-2">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="app-field-label font-medium">
              {{ t('mcpAccessTokens.httpGuide.endpointLabel') }}
            </span>
            <button
              type="button"
              class="app-button"
              :disabled="!endpointUrl"
              @click="copyText('url', endpointUrl)"
            >
              <Check v-if="copiedTarget === 'url'" class="size-4" aria-hidden="true" />
              <Copy v-else class="size-4" aria-hidden="true" />
              {{
                copiedTarget === 'url'
                  ? t('mcpAccessTokens.copied')
                  : t('mcpAccessTokens.httpGuide.copyEndpoint')
              }}
            </button>
          </div>
          <pre
            data-testid="mcp-http-endpoint"
            class="app-code-content overflow-x-auto whitespace-pre-wrap break-all rounded-md border border-border bg-background p-2.5 text-foreground"
            >{{ endpointUrl }}</pre>
        </div>

        <div class="space-y-2">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="app-field-label font-medium">
              {{ t('mcpAccessTokens.httpGuide.configLabel') }}
            </span>
            <button
              type="button"
              class="app-button"
              :disabled="!clientConfig"
              @click="copyText('config', clientConfig)"
            >
              <Check v-if="copiedTarget === 'config'" class="size-4" aria-hidden="true" />
              <Copy v-else class="size-4" aria-hidden="true" />
              {{
                copiedTarget === 'config'
                  ? t('mcpAccessTokens.copied')
                  : t('mcpAccessTokens.httpGuide.copyConfig')
              }}
            </button>
          </div>
          <pre
            data-testid="mcp-http-config"
            class="app-code-content overflow-x-auto whitespace-pre rounded-md border border-border bg-background p-3 text-foreground"
            >{{ clientConfig }}</pre>
        </div>

        <ul class="list-disc space-y-1.5 pl-5 text-sm leading-relaxed text-muted-foreground">
          <li>
            {{ t('mcpAccessTokens.httpGuide.notePat', { placeholder: MCP_PAT_PLACEHOLDER }) }}
          </li>
          <li>{{ t('mcpAccessTokens.httpGuide.noteHttps') }}</li>
          <li>{{ t('mcpAccessTokens.httpGuide.noteSession') }}</li>
        </ul>
      </template>
    </div>

    <template #footer>
      <button type="button" class="app-button-primary" @click="openModel = false">
        {{ t('common.close') }}
      </button>
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { Check, Copy } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { authApi } from '@/api/auth/auth';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import { useToast } from '@/composables/useToast';
  import type { MCPHTTPConfigResp } from '@/gen/proto/orbit/v1/auth/auth';
  import { isAbortError } from '@/utils/api-error';
  import {
    buildMcpHttpClientConfig,
    MCP_PAT_PLACEHOLDER,
    resolveMcpHttpEndpointUrl,
  } from '../mcpHttpGuide';

  const props = defineProps<{
    open: boolean;
  }>();

  const emit = defineEmits<{
    'update:open': [open: boolean];
  }>();

  const { t } = useI18n();
  const toast = useToast();

  const loading = ref(false);
  const loadError = ref('');
  const config = ref<MCPHTTPConfigResp | null>(null);
  const copiedTarget = ref<'url' | 'config' | null>(null);

  let active = true;
  let loadSeq = 0;
  let loadAbort: AbortController | undefined;
  let copiedTimer: ReturnType<typeof setTimeout> | undefined;

  const openModel = computed({
    get: () => props.open,
    set: (value) => emit('update:open', value),
  });

  const endpointUrl = computed(() =>
    config.value?.enabled ? resolveMcpHttpEndpointUrl(config.value.endpoint_path) : ''
  );

  const clientConfig = computed(() =>
    endpointUrl.value ? buildMcpHttpClientConfig(endpointUrl.value) : ''
  );

  function clearCopiedState() {
    if (copiedTimer) {
      clearTimeout(copiedTimer);
      copiedTimer = undefined;
    }
    copiedTarget.value = null;
  }

  function resetDialogState() {
    loadSeq += 1;
    loadAbort?.abort();
    loadAbort = undefined;
    loading.value = false;
    loadError.value = '';
    config.value = null;
    clearCopiedState();
  }

  async function loadConfig() {
    const seq = ++loadSeq;
    loadAbort?.abort();
    const controller = new AbortController();
    loadAbort = controller;
    loading.value = true;
    loadError.value = '';
    config.value = null;
    clearCopiedState();
    try {
      const response = await authApi.getMcpHttpConfig(controller.signal);
      if (!active || seq !== loadSeq) {
        return;
      }
      config.value = response;
    } catch (error) {
      if (!active || seq !== loadSeq || isAbortError(error)) {
        return;
      }
      loadError.value =
        error instanceof Error ? error.message : t('mcpAccessTokens.httpGuide.loadFailed');
    } finally {
      if (loadAbort === controller) {
        loadAbort = undefined;
      }
      if (active && seq === loadSeq) {
        loading.value = false;
      }
    }
  }

  async function copyText(target: 'url' | 'config', value: string) {
    if (!value) {
      return;
    }
    try {
      await navigator.clipboard.writeText(value);
      clearCopiedState();
      copiedTarget.value = target;
      copiedTimer = setTimeout(() => {
        if (active && copiedTarget.value === target) {
          copiedTarget.value = null;
        }
        copiedTimer = undefined;
      }, 1500);
      toast.success(t('mcpAccessTokens.copied'));
    } catch {
      toast.error(t('mcpAccessTokens.copyFailed'));
    }
  }

  watch(
    () => props.open,
    (isOpen) => {
      if (isOpen) {
        void loadConfig();
        return;
      }
      resetDialogState();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    resetDialogState();
  });
</script>
