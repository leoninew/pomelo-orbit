<template>
  <nav
    class="app-secondary-nav flex-1 overflow-x-auto overflow-y-hidden p-3 md:overflow-y-auto"
    :aria-label="t('app.secondaryNavAria')"
  >
    <!-- Collapsed: level-1 only, jump to first child -->
    <div v-if="collapsed" class="flex gap-2 md:flex-col md:gap-1">
      <RouterLink
        v-for="branch in items"
        :key="branch.key"
        :to="branch.path"
        class="app-nav-item relative flex h-10 shrink-0 items-center justify-center rounded-md px-3 text-sm outline-none transition-colors focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring md:px-0"
        :data-active="isBranchActive(branch) ? '' : undefined"
        :aria-current="isBranchActive(branch) ? 'page' : undefined"
        :aria-label="branch.label"
        :class="isBranchActive(branch) ? '' : 'text-muted-foreground hover:text-foreground'"
        :title="branch.label"
      >
        <component :is="branch.icon" class="size-4 shrink-0" aria-hidden="true" />
      </RouterLink>
    </div>

    <!-- Expanded: true two-level menu (L1 expandable, L2 routes) -->
    <div v-else class="flex gap-3 md:block md:space-y-5">
      <CollapsibleRoot
        v-for="branch in items"
        :key="branch.key"
        class="min-w-[10rem] shrink-0 md:min-w-0"
        :open="isOpen(branch.key)"
        @update:open="(open) => setOpen(branch.key, open)"
      >
        <CollapsibleTrigger
          class="app-nav-group-trigger flex w-full items-center gap-2 rounded-md px-2.5 text-sm transition-colors outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
          :class="
            isBranchActive(branch)
              ? 'text-foreground'
              : 'text-muted-foreground hover:text-foreground'
          "
        >
          <component :is="branch.icon" class="size-4 shrink-0" aria-hidden="true" />
          <AppTruncatedText :text="branch.label" class="flex-1 text-left" as-child>
            <span>{{ branch.label }}</span>
          </AppTruncatedText>
          <ChevronDown
            class="size-4 shrink-0 transition-transform duration-200 motion-reduce:transition-none"
            :class="isOpen(branch.key) ? 'rotate-0' : '-rotate-90'"
            aria-hidden="true"
          />
        </CollapsibleTrigger>

        <CollapsibleContent class="overflow-hidden data-[state=closed]:animate-none">
          <div class="app-nav-children mt-1 space-y-0.5">
            <RouterLink
              v-for="child in branch.children"
              :key="child.key"
              :to="child.path"
              class="app-nav-item relative flex h-9 items-center rounded-md pr-3 text-sm outline-none transition-colors focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
              :data-active="selectedKey === child.key ? '' : undefined"
              :aria-current="selectedKey === child.key ? 'page' : undefined"
              :class="
                selectedKey === child.key ? '' : 'text-muted-foreground hover:text-foreground'
              "
            >
              <AppTruncatedText :text="child.label" as-child>
                <span>{{ child.label }}</span>
              </AppTruncatedText>
            </RouterLink>
          </div>
        </CollapsibleContent>
      </CollapsibleRoot>
    </div>
  </nav>
</template>

<script setup lang="ts">
  import { ChevronDown } from '@lucide/vue';
  import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from 'reka-ui';
  import { reactive, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import type { ResolvedNavigationBranch } from '@/navigation';

  const props = defineProps<{
    items: ResolvedNavigationBranch[];
    selectedKey: string;
    collapsed?: boolean;
  }>();

  const { t } = useI18n({ useScope: 'global' });
  const openState = reactive<Record<string, boolean>>({});

  function isOpen(key: string) {
    return openState[key] ?? true;
  }

  function setOpen(key: string, open: boolean) {
    openState[key] = open;
  }

  function isBranchActive(branch: ResolvedNavigationBranch) {
    return branch.children.some((child) => child.key === props.selectedKey);
  }

  function syncOpenWithSelection() {
    for (const branch of props.items) {
      if (isBranchActive(branch)) {
        openState[branch.key] = true;
      }
    }
  }

  watch(
    () => [props.items, props.selectedKey] as const,
    () => {
      syncOpenWithSelection();
    },
    { immediate: true }
  );
</script>
