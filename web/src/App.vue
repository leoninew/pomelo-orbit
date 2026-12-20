<template>
  <div class="h-dvh min-h-0 bg-background text-foreground">
    <!-- Standalone auth handoff pages: no application chrome -->
    <RouterView v-if="isStandalonePage" />

    <!-- Main layout -->
    <div v-else class="flex h-full min-h-0 flex-col">
      <AppTopBar :current-module="currentPrimaryModule" />

      <div class="flex min-h-0 flex-1 flex-col overflow-hidden md:flex-row">
        <!-- Sidebar -->
        <aside
          :id="sidebarId"
          class="app-sidebar relative flex shrink-0 flex-col overflow-hidden bg-background transition-all duration-200 motion-reduce:transition-none"
          :class="effectiveCollapsed ? 'md:w-16' : 'md:w-60'"
          :data-collapsed="effectiveCollapsed ? '' : undefined"
        >
          <AppVerticalNav
            v-if="currentScope"
            :items="sidebarItems"
            :selected-key="selectedKey"
            :collapsed="effectiveCollapsed"
          />

          <div
            class="app-sidebar-footer relative mt-auto hidden shrink-0 items-center gap-1 p-3 md:flex"
            :class="effectiveCollapsed ? 'flex-col' : ''"
          >
            <AppUserMenu :collapsed="effectiveCollapsed" />
            <button
              v-if="currentScope"
              type="button"
              class="app-icon-button shrink-0"
              :aria-label="t(effectiveCollapsed ? 'app.expandSidebar' : 'app.collapseSidebar')"
              :title="t(effectiveCollapsed ? 'app.expandSidebar' : 'app.collapseSidebar')"
              :aria-controls="sidebarId"
              :aria-expanded="!effectiveCollapsed"
              @click="collapsed = !collapsed"
            >
              <PanelLeftClose v-if="!effectiveCollapsed" class="size-4" aria-hidden="true" />
              <PanelLeftOpen v-else class="size-4" aria-hidden="true" />
            </button>
          </div>
        </aside>

        <!-- Main content -->
        <main
          class="app-workspace-main flex min-h-0 min-w-0 flex-1 flex-col p-4"
          :class="isAssistant ? 'overflow-visible' : 'overflow-x-hidden overflow-y-auto'"
        >
          <div class="min-h-0 flex-1">
            <RouterView :key="workspaceViewKey" />
          </div>
        </main>
      </div>
      <div class="app-mobile-user-bar relative flex shrink-0 bg-background px-3 py-2 md:hidden">
        <AppUserMenu />
      </div>
    </div>

    <AppToaster />
  </div>
</template>

<script setup lang="ts">
  import '@/styles/workspace.css';
  import { PanelLeftClose, PanelLeftOpen } from '@lucide/vue';
  import { computed, onBeforeUnmount, onMounted, ref, useId } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute } from 'vue-router';
  import AppToaster from '@/components/ui/AppToaster.vue';
  import AppTopBar from '@/components/layout/AppTopBar.vue';
  import AppVerticalNav from '@/components/layout/AppVerticalNav.vue';
  import AppUserMenu from '@/components/layout/AppUserMenu.vue';
  import { useTheme } from '@/composables/useTheme';
  import {
    getNavigationScope,
    getPrimaryNavigationKey,
    resolveSecondaryNavigation,
  } from '@/navigation';
  import { useAuthStore } from '@/stores/auth';
  import { useProjectStore } from '@/stores/project';

  const DESKTOP_MEDIA_QUERY = '(min-width: 768px)';

  const route = useRoute();
  const authStore = useAuthStore();
  const projectStore = useProjectStore();
  const { t } = useI18n({ useScope: 'global' });
  useTheme();

  const sidebarId = useId();
  const collapsed = ref(false);
  const isDesktop = ref(
    typeof window !== 'undefined' && typeof window.matchMedia === 'function'
      ? window.matchMedia(DESKTOP_MEDIA_QUERY).matches
      : true
  );
  const effectiveCollapsed = computed(() => isDesktop.value && collapsed.value);

  let mediaQueryList: MediaQueryList | undefined;
  function handleMediaChange(event: MediaQueryListEvent) {
    isDesktop.value = event.matches;
  }

  onMounted(() => {
    if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
      mediaQueryList = window.matchMedia(DESKTOP_MEDIA_QUERY);
      isDesktop.value = mediaQueryList.matches;
      mediaQueryList.addEventListener('change', handleMediaChange);
    }
  });

  onBeforeUnmount(() => {
    mediaQueryList?.removeEventListener('change', handleMediaChange);
    mediaQueryList = undefined;
  });

  const currentScope = computed(() => getNavigationScope(route.path));
  const selectedKey = computed(() => (route.meta.menuKey as string) ?? '');
  const currentPrimaryModule = computed(() => getPrimaryNavigationKey(route.path));
  const isAssistant = computed(() => route.name === 'Assistant');
  const workspaceViewKey = computed(() =>
    route.meta.projectScoped ? `project:${String(route.params.projectId ?? '')}` : 'global'
  );

  const sidebarItems = computed(() => {
    if (!currentScope.value) {
      return [];
    }
    return resolveSecondaryNavigation(currentScope.value, {
      hasPermission: (permission) => authStore.hasPermission(permission),
      t: (key) => t(key),
      projectId: projectStore.activeProjectId,
    });
  });

  const isStandalonePage = computed(() => route.meta.standalone === true);
</script>
