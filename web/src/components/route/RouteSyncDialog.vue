<template>
  <AppDialog
    :open="open"
    :title="t('route.syncTitle')"
    width-class="w-[min(960px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <AppLoadingState v-if="previewLoading && !syncRow" size="compact" />
    <div v-else-if="preview || syncRow" class="max-h-96 overflow-auto" aria-live="polite">
      <table v-if="syncRow" class="app-data-table min-w-[680px] table-fixed">
        <colgroup>
          <col class="w-28" />
          <col class="w-28" />
          <col class="w-28" />
          <col />
          <col class="w-[16%]" />
        </colgroup>
        <thead>
          <tr>
            <th>{{ t('route.fields.name') }}</th>
            <th>{{ t('route.syncAction') }}</th>
            <th>{{ t('route.fields.protocol') }}</th>
            <th>{{ t('route.syncRule') }}</th>
            <th>{{ t('route.syncStatus') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td class="align-top break-words">
              <div>{{ syncRow.route_name || syncRow.route_id }}</div>
              <AppTooltip
                v-if="syncRow.external_file_changed"
                :content="t('route.externalFileChangedHint')"
              >
                <AppBadge
                  variant="default"
                  tone="warning"
                  class="mt-1 cursor-help gap-1"
                  tabindex="0"
                >
                  {{ t('route.externalFileChanged') }}
                  <Info class="size-3 shrink-0" aria-hidden="true" />
                </AppBadge>
              </AppTooltip>
            </td>
            <td class="align-top break-words">{{ t(`route.syncActions.${syncRow.action}`) }}</td>
            <td class="align-top break-words">
              <AppTooltip
                :content="
                  syncRow.cert_type
                    ? certificateLabel(syncRow.cert_type, syncRow.acme_challenge)
                    : undefined
                "
              >
                <span
                  class="inline-flex items-center gap-1 whitespace-nowrap text-sm"
                  :class="syncRow.cert_type ? 'cursor-help' : undefined"
                  :tabindex="syncRow.cert_type ? 0 : undefined"
                >
                  {{ syncRow.rule?.protocol.toUpperCase() }}
                  <Info v-if="syncRow.cert_type" class="size-3 shrink-0" aria-hidden="true" />
                </span>
              </AppTooltip>
            </td>
            <td class="align-top break-words">
              <p v-if="syncRow.rule?.match">{{ syncRow.rule.match }}</p>
              <p v-if="syncRow.rule?.target">-&gt; {{ syncRow.rule.target }}</p>
            </td>
            <td class="align-top break-words">
              <AppTooltip :content="syncRow.status === 'failed' ? syncRow.reason : undefined">
                <AppBadge
                  variant="status"
                  :tone="syncStatusTone(syncRow.status)"
                  :class="syncRow.status === 'failed' ? 'cursor-help' : undefined"
                  :tabindex="syncRow.status === 'failed' ? 0 : undefined"
                >
                  {{ t(`route.syncStatuses.${syncRow.status}`) }}
                  <Info
                    v-if="syncRow.status === 'failed'"
                    class="size-3 shrink-0"
                    aria-hidden="true"
                  />
                </AppBadge>
              </AppTooltip>
            </td>
          </tr>
        </tbody>
      </table>
      <p v-else class="text-sm text-muted-foreground">{{ t('route.syncEmpty') }}</p>
    </div>
    <label
      v-if="preview && hasExternalFileChanged"
      class="flex cursor-pointer items-center gap-2 rounded-md border border-[var(--orbit-signal-warning-border)] bg-[var(--orbit-signal-warning-soft)] px-3 py-2 text-sm text-foreground"
    >
      <input
        v-model="forceOverwrite"
        type="checkbox"
        class="app-checkbox"
        :disabled="syncOperating || previewLoading"
      />
      <span>{{ t('route.forceOverwriteExternalChanges') }}</span>
    </label>
    <p v-if="previewError" class="app-field-error break-words" role="alert">
      {{ previewError }}
    </p>
    <template #footer>
      <AppDialogActions
        v-if="syncOperating || !syncRow || needsFreshPreview || preview"
        :busy="syncOperating"
        :confirm-disabled="previewLoading || (!canRetryPreview && !preview?.item)"
        :confirm-label="canRetryPreview ? t('route.retryPreview') : t('route.actions.sync')"
        @cancel="close"
        @confirm="confirm"
      />
      <button v-else type="button" class="app-button" @click="close">
        {{ t('common.close') }}
      </button>
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';
  import { Info } from '@lucide/vue';
  import { useI18n } from 'vue-i18n';
  import { routeApi } from '@/api/route/route';
  import AppBadge, { type BadgeTone } from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import type {
    RouteSyncPlanItemResp,
    RouteSyncPreviewResp,
  } from '@/gen/proto/orbit/v1/route/route';
  import { useProjectStore } from '@/stores/project';
  import { useToast } from '@/composables/useToast';
  import { ApiError } from '@/utils/api-error';

  type SyncStatus = 'pending' | 'processing' | 'completed' | 'failed';
  interface SyncRow extends RouteSyncPlanItemResp {
    status: SyncStatus;
    reason?: string;
  }

  const props = defineProps<{
    open: boolean;
    routeId?: string;
    orphanRouteName?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [open: boolean];
    synced: [];
    finished: [];
  }>();

  const { t, te } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();
  const { loading: previewLoading, execute: executePreview } = useAbortableRequest();
  const { loading: syncOperating, execute: executeSync } = useAbortableRequest();
  const preview = ref<RouteSyncPreviewResp>();
  const previewError = ref('');
  const needsFreshPreview = ref(false);
  const forceOverwrite = ref(false);
  const syncRow = ref<SyncRow>();
  const canRetryPreview = computed(
    () => !preview.value && (needsFreshPreview.value || previewError.value !== '')
  );
  const hasExternalFileChanged = computed(() =>
    Boolean(preview.value?.item?.external_file_changed)
  );

  watch(
    () => props.open,
    (open) => {
      if (open) {
        void loadPreview();
      } else {
        reset();
      }
    },
    { immediate: true }
  );

  function reset() {
    preview.value = undefined;
    previewError.value = '';
    needsFreshPreview.value = false;
    forceOverwrite.value = false;
    syncRow.value = undefined;
  }

  function close() {
    if (!syncOperating.value) {
      emit('update:open', false);
    }
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      close();
    }
  }

  async function loadPreview() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error(t('route.toast.selectProjectRequired'));
      close();
      return;
    }
    preview.value = undefined;
    previewError.value = '';
    forceOverwrite.value = false;
    try {
      await executePreview(async () => {
        const req = props.orphanRouteName
          ? { route_id: '', orphan_route_name: props.orphanRouteName }
          : { route_id: props.routeId ?? '', orphan_route_name: '' };
        preview.value = await routeApi.previewSync(projectId, req);
        syncRow.value = preview.value.item
          ? { ...preview.value.item, status: 'pending' }
          : undefined;
      });
      needsFreshPreview.value = false;
    } catch (error) {
      previewError.value = syncFailureReason(
        error instanceof ApiError ? (error.code ?? '') : '',
        error instanceof Error ? error.message : t('route.syncPreviewFailed')
      );
      toast.error(previewError.value);
    }
  }

  async function confirm() {
    if (syncOperating.value || previewLoading.value) {
      return;
    }
    if (canRetryPreview.value) {
      await loadPreview();
      return;
    }
    const projectId = projectStore.activeProjectId;
    const currentItem = preview.value?.item;
    if (!projectId || !currentItem) {
      return;
    }
    previewError.value = '';
    preview.value = undefined;
    syncRow.value = { ...currentItem, status: 'processing', reason: undefined };

    try {
      await executeSync(async () => {
        let succeeded = false;
        let failureReason = '';
        try {
          const response = await routeApi.confirmSync(projectId, {
            route_id: currentItem.route_id,
            business_hash: currentItem.business_hash,
            publication_hash: currentItem.publication_hash,
            force_overwrite: forceOverwrite.value,
          });
          const result = response.result;
          if (!result) {
            throw new Error(t('route.syncFailed'));
          }
          if (result.code === 'route_sync_completed') {
            syncRow.value = { ...currentItem, status: 'completed' };
            succeeded = true;
          } else {
            failureReason = syncFailureReason(
              result.code,
              result.error,
              result.cleanup,
              result.recovery
            );
            syncRow.value = { ...currentItem, status: 'failed', reason: failureReason };
          }
        } catch (error) {
          failureReason = syncFailureReason(
            error instanceof ApiError ? (error.code ?? '') : '',
            error instanceof Error ? error.message : t('route.syncFailed')
          );
          syncRow.value = { ...currentItem, status: 'failed', reason: failureReason };
        }

        if (succeeded) {
          needsFreshPreview.value = false;
          toast.success(t('route.syncConfigurationComplete'));
          emit('synced');
          emit('update:open', false);
        } else {
          needsFreshPreview.value = true;
          toast.error(`${currentItem.route_name || currentItem.route_id}: ${failureReason}`);
        }
      });
    } finally {
      emit('finished');
    }
  }

  function certificateLabel(type: string, challenge: string) {
    if (type === 'manual') {
      return 'PEM';
    }
    if (type === 'mkcert') {
      return 'mkcert';
    }
    return `Let's Encrypt · ${challenge === 'dns' ? 'DNS-01' : 'HTTP-01'}`;
  }

  function syncStatusTone(status: SyncStatus): BadgeTone {
    const tones: Record<SyncStatus, BadgeTone> = {
      pending: 'default',
      processing: 'info',
      completed: 'success',
      failed: 'error',
    };
    return tones[status];
  }

  function syncFailureReason(code: string, error: string, cleanup?: string, recovery?: string) {
    if (cleanup === 'failed') {
      return t('route.syncCleanupFailed');
    }
    const key = `route.syncErrorCodes.${code}`;
    const reason = te(key) ? t(key) : error || t('route.syncFailed');
    return recovery === 'failed' ? t('route.syncRecoveryFailed', { reason }) : reason;
  }
</script>
