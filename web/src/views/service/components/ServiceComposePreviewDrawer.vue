<template>
  <AppDrawer
    :open="isOpen"
    :title="t('application.detail.drawer.composePreview')"
    width-class="w-[min(960px,100vw)]"
    body-class="min-h-0 flex-1 overflow-hidden p-0"
    @update:open="handleOpenChange"
  >
    <div class="flex h-full flex-col gap-3 p-6">
      <label v-if="isStandardService" class="flex shrink-0 items-center gap-2">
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
      <button class="app-button" @click="close">
        {{ t('application.detail.actions.close') }}
      </button>
    </template>
  </AppDrawer>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { serviceApi } from '@/api/service/service';
  import AppDrawer from '@/components/ui/AppDrawer.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import MonacoEditor from '@/components/ui/MonacoEditor.vue';
  import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';

  const props = defineProps<{
    service: ServiceResp | undefined;
    projectId: string | null;
  }>();

  const { t } = useI18n();

  const isOpen = ref(false);
  const loading = ref(false);
  const content = ref('');
  const previewError = ref('');
  const joinTraefikNetwork = ref(true);

  let previewRequestSeq = 0;

  const isStandardService = computed(() => props.service?.application_kind === 'standard');

  function close() {
    previewRequestSeq += 1;
    isOpen.value = false;
    loading.value = false;
    content.value = '';
    previewError.value = '';
  }

  function handleOpenChange(openValue: boolean) {
    if (!openValue) {
      close();
    }
  }

  async function open() {
    joinTraefikNetwork.value = true;
    await refreshPreview();
  }

  async function refreshPreview() {
    const current = props.service;
    const projectId = props.projectId;
    if (!current || !projectId) {
      return;
    }
    const requestSeq = ++previewRequestSeq;
    content.value = '';
    previewError.value = '';
    isOpen.value = true;
    loading.value = true;
    try {
      const result = await serviceApi.preview(projectId, current.id, {
        join_traefik_network: joinTraefikNetwork.value,
      });
      if (
        requestSeq !== previewRequestSeq ||
        props.projectId !== projectId ||
        props.service?.id !== current.id
      ) {
        return;
      }
      content.value = result.compose_yaml;
    } catch (error) {
      if (
        requestSeq !== previewRequestSeq ||
        props.projectId !== projectId ||
        props.service?.id !== current.id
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
    () => [props.projectId, props.service?.id] as const,
    () => {
      close();
    }
  );

  onUnmounted(() => {
    previewRequestSeq += 1;
  });

  defineExpose({
    open,
    close,
  });
</script>
