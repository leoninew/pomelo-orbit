<template>
  <nav
    v-if="items.length > 0"
    :aria-label="t('app.breadcrumbAria')"
    class="min-w-0 max-w-full overflow-x-auto py-0.5 text-sm text-muted-foreground"
  >
    <ol class="flex min-w-max items-center gap-1.5 whitespace-nowrap">
      <li
        v-for="(item, index) in items"
        :key="`${index}:${item.to ?? ''}:${item.label ?? item.labelKey ?? ''}`"
        class="flex items-center gap-1.5"
      >
        <ChevronRight v-if="index > 0" class="size-3 shrink-0" aria-hidden="true" />
        <AppTruncatedText v-if="item.to" :text="itemLabel(item)" class="max-w-60" as-child>
          <RouterLink
            :to="item.to"
            :aria-current="index === items.length - 1 ? 'page' : undefined"
            class="rounded-sm outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
          >
            {{ itemLabel(item) }}
          </RouterLink>
        </AppTruncatedText>
        <AppTruncatedText v-else :text="itemLabel(item)" class="max-w-60" as-child>
          <span :aria-current="index === items.length - 1 ? 'page' : undefined">
            {{ itemLabel(item) }}
          </span>
        </AppTruncatedText>
      </li>
    </ol>
  </nav>
</template>

<script setup lang="ts">
  import { ChevronRight } from '@lucide/vue';
  import { useI18n } from 'vue-i18n';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';

  interface BreadcrumbItem {
    label?: string;
    labelKey?: string;
    to?: string;
  }

  defineProps<{
    items: BreadcrumbItem[];
  }>();

  const { t } = useI18n({ useScope: 'global' });

  function itemLabel(item: BreadcrumbItem): string {
    return item.label ?? (item.labelKey ? t(item.labelKey) : '');
  }
</script>
