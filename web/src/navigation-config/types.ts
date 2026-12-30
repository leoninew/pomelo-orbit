import type { Component } from 'vue';

export type PrimaryNavigationKey = 'pipeline' | 'deployment' | 'assistant' | 'settings';
export type NavigationScope = 'home' | PrimaryNavigationKey;

/** Level-2 leaf (navigable route). */
export interface NavigationLeaf {
  key: string;
  labelKey: string;
  path: string;
  projectScoped?: boolean;
  permission?: string;
}

/** Level-1 parent (expandable; not a route by itself). */
export interface NavigationBranch {
  key: string;
  labelKey: string;
  icon: Component;
  children: NavigationLeaf[];
}

export interface PrimaryNavigationEntry {
  key: PrimaryNavigationKey;
  labelKey: string;
  path: string;
  projectScoped?: boolean;
  permission?: string;
}

export interface ResolvedPrimaryNavigationEntry {
  key: PrimaryNavigationKey;
  label: string;
  labelKey: string;
  path: string;
}

export interface ResolvedNavigationLeaf {
  key: string;
  label: string;
  path: string;
}

export interface ResolvedNavigationBranch {
  key: string;
  label: string;
  icon: Component;
  /** First child path; used when the sidebar is collapsed. */
  path: string;
  children: ResolvedNavigationLeaf[];
}

export type ResolveNavigationOptions = {
  hasPermission: (permission: string) => boolean;
  t: (key: string) => string;
  projectId: string | null;
};
