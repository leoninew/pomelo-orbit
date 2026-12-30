export type {
  NavigationBranch,
  NavigationLeaf,
  NavigationScope,
  PrimaryNavigationEntry,
  PrimaryNavigationKey,
  ResolvedNavigationBranch,
  ResolvedNavigationLeaf,
  ResolvedPrimaryNavigationEntry,
  ResolveNavigationOptions,
} from './navigation-config/types';
export {
  firstNavigationPath,
  getSecondaryNavigationTitle,
  resolvePrimaryNavigation,
  resolveSecondaryNavigation,
} from './navigation-config/resolve';
export {
  getNavigationScope,
  getPrimaryNavigationKey,
  resolveProjectSwitchTarget,
} from './navigation-config/scope';
