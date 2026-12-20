<template>
  <AppBadge v-if="display.kind === 'local'">{{ t('artifact.storageTypes.local') }}</AppBadge>
  <template v-else-if="display.kind === 'registry'">
    <AppTruncatedText v-if="truncate" :text="display.registryName" as-child>
      <router-link
        :to="projectPath(projectId, `/artifact-registry/${display.registryId}`)"
        class="app-link"
      >
        {{ display.registryName }}
      </router-link>
    </AppTruncatedText>
    <router-link
      v-else
      :to="projectPath(projectId, `/artifact-registry/${display.registryId}`)"
      class="app-link"
    >
      {{ display.registryName }}
    </router-link>
  </template>
  <div v-else-if="truncate" class="flex min-w-0 items-center gap-1.5">
    <AppTruncatedText :text="display.registryName" class="min-w-0 text-muted-foreground" />
    <AppBadge class="shrink-0">{{ t('artifact.deleted') }}</AppBadge>
  </div>
  <span v-else class="inline-flex flex-wrap items-center gap-1.5">
    <span>{{ display.registryName }}</span>
    <AppBadge>{{ t('artifact.deleted') }}</AppBadge>
  </span>
</template>

<script setup lang="ts">
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import { resolveArtifactStorageDisplay, type ArtifactStorageSource } from './artifactStorage';
  import { projectPath } from '@/router/projectScope';

  const props = withDefaults(
    defineProps<{
      projectId: string;
      artifact: ArtifactStorageSource;
      truncate?: boolean;
    }>(),
    { truncate: false }
  );

  const { t } = useI18n();
  const display = computed(() => resolveArtifactStorageDisplay(props.artifact));
</script>
