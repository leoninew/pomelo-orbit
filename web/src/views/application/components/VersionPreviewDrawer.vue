<template>
  <AppDrawer
    :open="open"
    :title="t('application.detail.drawer.composePreview')"
    width-class="w-[min(960px,100vw)]"
    body-class="min-h-0 flex-1 overflow-hidden p-0"
    @update:open="handleOpenChange"
  >
    <div class="flex h-full flex-col gap-3 p-6">
      <label v-if="showTraefikToggle" class="flex shrink-0 items-center gap-2">
        <input
          v-model="joinTraefikNetwork"
          type="checkbox"
          class="app-checkbox"
          @change="refreshPreview"
        />
        <span class="text-sm text-foreground">{{ t('service.deploy.joinTraefikNetwork') }}</span>
      </label>
      <AppLoadingState v-if="loading" class="flex-1 items-center" size="section" />
      <div
        v-else-if="previewError"
        class="rounded-md border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm text-destructive"
      >
        {{ previewError }}
      </div>
      <div v-else class="min-h-0 flex-1">
        <MonacoEditor :model-value="content" language="yaml" height="100%" :readonly="true" />
      </div>
    </div>
    <template #footer>
      <button class="app-button" @click="handleOpenChange(false)">
        {{ t('application.detail.actions.close') }}
      </button>
    </template>
  </AppDrawer>
</template>

<script setup lang="ts">
  import { onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import AppDrawer from '@/components/ui/AppDrawer.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import MonacoEditor from '@/components/ui/MonacoEditor.vue';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      versionId: string;
      showTraefikToggle?: boolean;
    }>(),
    {
      showTraefikToggle: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
  }>();

  const { t } = useI18n();

  const loading = ref(false);
  const content = ref('');
  const previewError = ref('');
  const joinTraefikNetwork = ref(true);
  let previewRequestSeq = 0;

  function resetState() {
    previewRequestSeq += 1;
    loading.value = false;
    content.value = '';
    previewError.value = '';
  }

  function handleOpenChange(openValue: boolean) {
    if (!openValue) {
      resetState();
    }
    emit('update:open', openValue);
  }

  async function refreshPreview() {
    const requestSeq = ++previewRequestSeq;
    const projectId = props.projectId;
    const versionId = props.versionId;
    content.value = '';
    previewError.value = '';
    if (!props.open || !versionId) {
      loading.value = false;
      return;
    }
    if (!projectId) {
      loading.value = false;
      previewError.value = t('application.toast.selectProjectRequired');
      return;
    }
    loading.value = true;
    try {
      const result = await applicationApi.previewVersion(
        projectId,
        versionId,
        props.showTraefikToggle ? { join_traefik_network: joinTraefikNetwork.value } : {}
      );
      if (
        requestSeq !== previewRequestSeq ||
        !props.open ||
        props.projectId !== projectId ||
        props.versionId !== versionId
      ) {
        return;
      }
      content.value = result.compose_yaml;
    } catch (error) {
      if (
        requestSeq !== previewRequestSeq ||
        !props.open ||
        props.projectId !== projectId ||
        props.versionId !== versionId
      ) {
        return;
      }
      previewError.value =
        error instanceof Error ? error.message : t('application.toast.loadPreviewFailed');
    } finally {
      if (requestSeq === previewRequestSeq) {
        loading.value = false;
      }
    }
  }

  watch(
    () => [props.open, props.versionId, props.projectId] as const,
    ([open]) => {
      if (!open) {
        resetState();
        return;
      }
      joinTraefikNetwork.value = true;
      void refreshPreview();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    previewRequestSeq += 1;
  });
</script>
