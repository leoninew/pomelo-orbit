<template>
  <NavigationMenuRoot
    :model-value="modelValue"
    :aria-label="ariaLabel"
    :delay-duration="delayDuration"
    :skip-delay-duration="skipDelayDuration"
    v-bind="$attrs"
  >
    <NavigationMenuList :class="listClass">
      <NavigationMenuItem
        v-for="item in items"
        :key="item.key"
        :value="item.key"
        :class="itemClass"
      >
        <NavigationMenuLink as-child :active="item.active">
          <slot name="item" :item="item" />
        </NavigationMenuLink>
      </NavigationMenuItem>
    </NavigationMenuList>
  </NavigationMenuRoot>
</template>

<script setup lang="ts">
  import {
    NavigationMenuItem,
    NavigationMenuLink,
    NavigationMenuList,
    NavigationMenuRoot,
  } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });

  export interface AppNavigationMenuItem {
    key: string;
    label: string;
    to: string;
    active?: boolean;
  }

  withDefaults(
    defineProps<{
      modelValue?: string;
      items: AppNavigationMenuItem[];
      ariaLabel?: string;
      delayDuration?: number;
      skipDelayDuration?: number;
      listClass?: string;
      itemClass?: string;
    }>(),
    {
      modelValue: undefined,
      ariaLabel: undefined,
      delayDuration: 100,
      skipDelayDuration: 200,
      listClass: 'flex h-full min-w-max items-center gap-1',
      itemClass: undefined,
    }
  );
</script>
