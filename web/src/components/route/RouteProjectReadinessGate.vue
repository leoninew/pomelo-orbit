<template>
  <AppLoadingState v-if="!checked" size="section" />
  <div v-else-if="!ready" class="app-list-surface">
    <p v-if="error" class="py-16 text-center text-sm text-destructive">
      {{ error }}
    </p>
    <AppEmptyState v-else>
      <div class="flex flex-wrap items-center justify-center">
        <span>{{ t('route.initializationRequired') }}</span>
        <router-link
          v-if="projectId"
          :to="{
            name: 'ProjectInitialization',
            params: { id: projectId },
            query: { returnTo },
          }"
          class="app-link"
        >
          {{ t('project.initialization.title') }}
        </router-link>
      </div>
    </AppEmptyState>
  </div>
  <slot v-else />
</template>

<script setup lang="ts">
  import { ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { projectInitializationApi } from '@/api/project/initialization';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';

  const props = defineProps<{
    projectId: string | null;
    returnTo: string;
  }>();

  const emit = defineEmits<{
    ready: [projectId: string];
  }>();

  const { t } = useI18n();
  const ready = ref(false);
  const checked = ref(false);
  const error = ref('');
  let checkGeneration = 0;

  async function checkReadiness(projectId: string | null) {
    const generation = ++checkGeneration;
    ready.value = false;
    checked.value = false;
    error.value = '';
    if (!projectId) {
      checked.value = true;
      return;
    }
    try {
      const status = await projectInitializationApi.getStatus(projectId);
      if (generation !== checkGeneration || props.projectId !== projectId) {
        return;
      }
      checked.value = true;
      if (status.status !== 'ready') {
        return;
      }
      ready.value = true;
      emit('ready', projectId);
    } catch {
      if (generation === checkGeneration && props.projectId === projectId) {
        error.value = t('route.toast.loadFailed');
        checked.value = true;
      }
    }
  }

  watch(
    () => props.projectId,
    (projectId) => {
      void checkReadiness(projectId);
    },
    { immediate: true }
  );
</script>
