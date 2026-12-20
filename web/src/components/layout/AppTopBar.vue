<template>
  <header
    class="app-topbar sticky top-0 z-40 flex min-h-14 shrink-0 items-center overflow-hidden px-3 md:h-14 md:px-0 md:pr-5"
  >
    <RouterLink
      :to="homeLink"
      class="app-brand-link flex h-14 w-auto shrink-0 items-center gap-2.5 rounded-md px-2 outline-none transition-colors sm:px-3 md:h-full"
      :aria-label="t('app.homeAria')"
    >
      <img
        src="/logo-128.png"
        alt=""
        aria-hidden="true"
        class="app-brand-image size-7"
        width="28"
        height="28"
      />
      <div class="hidden flex-col sm:flex">
        <span class="app-brand-name text-base font-medium leading-tight tracking-normal">
          Pomelo Orbit
        </span>
        <span v-if="runtimeConfig.envLabel" class="app-brand-env text-sm leading-tight">
          {{ runtimeConfig.envLabel }}
        </span>
      </div>
    </RouterLink>

    <span class="app-topbar-divider hidden md:block" aria-hidden="true" />

    <NavigationMenuRoot
      :model-value="currentModule ?? undefined"
      class="app-primary-nav flex h-14 min-w-0 flex-1 overflow-x-auto md:h-full md:flex-none"
      :aria-label="t('app.primaryNavAria')"
      :delay-duration="100"
      :skip-delay-duration="200"
    >
      <NavigationMenuList class="flex h-full min-w-max items-center gap-1">
        <NavigationMenuItem
          v-for="item in localizedPrimaryNavigation"
          :key="item.key"
          :value="item.key"
          class="app-module-item flex items-center"
        >
          <NavigationMenuLink as-child :active="isActive(item.key)">
            <RouterLink
              :to="item.path"
              class="app-module-link flex items-center justify-center gap-2 px-3 text-sm outline-none transition-colors md:px-4"
              :data-active="isActive(item.key) ? '' : undefined"
            >
              <component
                :is="primaryModuleIcon(item.key)"
                class="app-module-icon size-4 shrink-0"
                aria-hidden="true"
              />
              <span>{{ item.label }}</span>
            </RouterLink>
          </NavigationMenuLink>
        </NavigationMenuItem>
      </NavigationMenuList>
    </NavigationMenuRoot>

    <div class="hidden flex-1 md:block" />

    <ToolbarRoot
      class="app-global-tools hidden items-center md:flex"
      :aria-label="t('app.globalToolbarAria')"
    >
      <ToolbarButton
        class="app-topbar-tool inline-flex size-9 items-center justify-center rounded-md outline-none transition-colors"
        :aria-label="themeLabel"
        :title="themeLabel"
        @click="cycleTheme"
      >
        <Monitor v-if="theme === 'system'" class="size-4" aria-hidden="true" />
        <Sun v-else-if="theme === 'light'" class="size-4" aria-hidden="true" />
        <Moon v-else class="size-4" aria-hidden="true" />
      </ToolbarButton>
      <ToolbarButton
        class="app-topbar-tool inline-flex h-9 min-w-12 items-center justify-center gap-1.5 rounded-md px-2 text-sm outline-none transition-colors"
        :aria-label="switchLocaleLabel"
        :title="switchLocaleLabel"
        @click="toggleLocale"
      >
        <Languages class="size-4" aria-hidden="true" />
        <span>{{ nextLocaleShortName }}</span>
      </ToolbarButton>
    </ToolbarRoot>

    <span class="app-topbar-divider hidden md:block" aria-hidden="true" />

    <DropdownMenuRoot @update:open="handleProjectMenuOpenChange">
      <DropdownMenuTrigger
        class="app-project-switcher ml-1 flex max-w-44 cursor-pointer items-center gap-2 rounded-md outline-none transition-colors md:ml-0 md:max-w-56"
        :aria-label="t('app.projectMenuAria', { project: activeProjectLabel })"
      >
        <span
          class="app-project-switcher-badge inline-flex size-5 shrink-0 items-center justify-center rounded"
        >
          <Cloud class="size-3.5 shrink-0" aria-hidden="true" />
        </span>
        <AppTruncatedText :text="activeProjectLabel" class="text-sm" as-child>
          <span>{{ activeProjectLabel }}</span>
        </AppTruncatedText>
        <ChevronDown class="app-project-switcher-caret size-4 shrink-0" aria-hidden="true" />
      </DropdownMenuTrigger>
      <DropdownMenuPortal>
        <DropdownMenuContent
          class="app-popover-content min-w-56 max-w-[calc(100vw-1rem)] overflow-y-auto data-[state=open]:animate-slideDownAndFade motion-reduce:animate-none"
          align="end"
          :side-offset="8"
        >
          <div v-if="projectStore.loading" class="px-3 py-2 text-sm text-muted-foreground">
            {{ t('common.loading') }}
          </div>
          <div
            v-else-if="projectLoadError"
            class="flex flex-col items-start gap-2 px-3 py-2 text-sm text-destructive"
            role="alert"
          >
            <span>{{ projectLoadError }}</span>
            <button type="button" class="app-button" @click.stop="retryLoadProjects">
              {{ t('common.retry') }}
            </button>
          </div>
          <template v-else>
            <DropdownMenuItem
              v-for="project in projectStore.activeProjects"
              :key="project.id"
              class="app-option-item justify-start gap-2"
              :disabled="switchingProject"
              :data-selected="project.id === projectStore.activeProjectId ? '' : undefined"
              @select="handleSwitchProject(project.id)"
            >
              <AppTruncatedText :text="project.name" class="flex-1" as-child>
                <span>{{ project.name }}</span>
              </AppTruncatedText>
              <span class="shrink-0 text-sm text-muted-foreground">{{ project.code }}</span>
              <Check
                v-if="project.id === projectStore.activeProjectId"
                class="size-4 shrink-0 text-primary"
                aria-hidden="true"
              />
            </DropdownMenuItem>
            <div
              v-if="projectStore.activeProjects.length === 0"
              class="px-3 py-2 text-sm text-muted-foreground"
            >
              {{ t('project.noProjects') }}
            </div>
          </template>
        </DropdownMenuContent>
      </DropdownMenuPortal>
    </DropdownMenuRoot>
  </header>
</template>

<script setup lang="ts">
  import {
    ChevronDown,
    Check,
    Cloud,
    Languages,
    Monitor,
    Moon,
    Rocket,
    SlidersHorizontal,
    Sparkles,
    Sun,
    Workflow,
  } from '@lucide/vue';
  import { computed, onBeforeUnmount, ref, type Component } from 'vue';
  import { useRouter } from 'vue-router';
  import { useI18n } from 'vue-i18n';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import {
    resolvePrimaryNavigation,
    resolveProjectSwitchTarget,
    type PrimaryNavigationKey,
  } from '@/navigation';
  import { useAuthStore } from '@/stores/auth';
  import { useProjectStore } from '@/stores/project';
  import { isProjectInitializationPath, projectPath } from '@/router/projectScope';
  import { useTheme } from '@/composables/useTheme';
  import { setLocale, type Locale } from '@/i18n';
  import { useToast } from '@/composables/useToast';
  import runtimeConfig from '@/config';
  import {
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuPortal,
    DropdownMenuRoot,
    DropdownMenuTrigger,
    NavigationMenuItem,
    NavigationMenuLink,
    NavigationMenuList,
    NavigationMenuRoot,
    ToolbarButton,
    ToolbarRoot,
  } from 'reka-ui';
  import { isAbortError } from './passwordChangeForm';

  const props = defineProps<{
    currentModule: PrimaryNavigationKey | null;
  }>();

  const router = useRouter();
  const authStore = useAuthStore();
  const projectStore = useProjectStore();
  const { theme, cycleTheme } = useTheme();
  const { t, locale } = useI18n({ useScope: 'global' });
  const toast = useToast();

  const projectLoadError = ref('');
  const switchingProject = ref(false);
  let active = true;
  let projectsAbort: AbortController | undefined;

  const homeLink = computed(() =>
    projectStore.activeProjectId ? projectPath(projectStore.activeProjectId) : '/projects'
  );

  const activeProjectLabel = computed(
    () => projectStore.activeProjectName ?? t('project.noProjects')
  );

  const themeLabel = computed(() => t(`theme.${theme.value}`));

  const localizedPrimaryNavigation = computed(() =>
    resolvePrimaryNavigation({
      hasPermission: (permission) => authStore.hasPermission(permission),
      t: (key) => t(key),
      projectId: projectStore.activeProjectId,
    })
  );

  const nextLocale = computed<Locale>(() => (locale.value === 'zh-CN' ? 'en-US' : 'zh-CN'));
  const nextLocaleShortName = computed(() => (nextLocale.value === 'zh-CN' ? '中' : 'EN'));
  const switchLocaleLabel = computed(() => {
    const localeName = t(`language.${nextLocale.value === 'zh-CN' ? 'zhCN' : 'enUS'}`);
    return t('language.switchTo', { language: localeName });
  });

  function toggleLocale() {
    setLocale(nextLocale.value);
  }

  const moduleIcons: Record<PrimaryNavigationKey, Component> = {
    assistant: Sparkles,
    pipeline: Workflow,
    deployment: Rocket,
    settings: SlidersHorizontal,
  };

  function primaryModuleIcon(moduleKey: PrimaryNavigationKey) {
    return moduleIcons[moduleKey];
  }

  function isActive(moduleKey: PrimaryNavigationKey) {
    return props.currentModule === moduleKey;
  }

  async function loadProjects() {
    if (projectStore.loading) {
      return;
    }
    projectLoadError.value = '';
    projectsAbort?.abort();
    const controller = new AbortController();
    projectsAbort = controller;
    try {
      await projectStore.fetchProjects(controller.signal);
    } catch (error: unknown) {
      if (!active || isAbortError(error)) {
        return;
      }
      projectLoadError.value =
        error instanceof Error && error.message ? error.message : t('project.loadFailed');
    } finally {
      if (projectsAbort === controller) {
        projectsAbort = undefined;
      }
    }
  }

  function handleProjectMenuOpenChange(open: boolean) {
    if (open && (projectStore.projects.length === 0 || projectLoadError.value)) {
      void loadProjects();
    }
  }

  function retryLoadProjects() {
    void loadProjects();
  }

  async function handleSwitchProject(projectId: string) {
    if (switchingProject.value || projectId === projectStore.activeProjectId) {
      return;
    }
    switchingProject.value = true;
    const current = router.currentRoute.value;
    try {
      const target = resolveProjectSwitchTarget(current, projectId);
      if (target === null) {
        projectStore.setActiveProject(projectId);
        return;
      }
      if (isProjectInitializationPath(current.path)) {
        projectStore.setActiveProject(projectId);
        await router.push(target);
        return;
      }
      await router.push(target);
    } catch (error: unknown) {
      if (!active) {
        return;
      }
      toast.error(
        error instanceof Error && error.message ? error.message : t('project.loadFailed')
      );
    } finally {
      if (active) {
        switchingProject.value = false;
      }
    }
  }

  onBeforeUnmount(() => {
    active = false;
    projectsAbort?.abort();
    projectsAbort = undefined;
  });
</script>
