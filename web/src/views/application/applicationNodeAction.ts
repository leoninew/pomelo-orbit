import type { VersionComponentResp, VersionResp } from '@/gen/proto/orbit/v1/application/version';
import type { VersionTreeSelection } from './versionTree';

export interface ApplicationNodeActionHandlers {
  operating: () => boolean;
  versions: () => VersionResp[];
  versionDetails: Record<string, VersionResp>;
  selectNode: (node: VersionTreeSelection) => void;
  openComponentIdentityDialog: (versionId: string, component: VersionComponentResp) => void;
  openComponentEditDialog: (versionId: string, component: VersionComponentResp) => void;
  openComponentDeleteDialog: (versionId: string, component: VersionComponentResp) => void;
  openComponentCreateDialog: (versionId: string) => void;
  openEditVersionModal: (version: VersionResp) => void;
  openDeleteVersionModal: (version: VersionResp) => void;
  openForkModal: (version: VersionResp) => void;
  openPreviewDrawer: (versionId: string) => void;
  handlePublish: (versionId: string) => Promise<void>;
  handleUnpublish: (versionId: string) => Promise<void>;
}

export function dispatchApplicationNodeAction(
  action: string,
  node: VersionTreeSelection,
  handlers: ApplicationNodeActionHandlers
): void {
  if (handlers.operating()) {
    return;
  }
  const version = handlers.versions().find((item) => item.id === node.versionId);
  if (!version) {
    return;
  }
  const component = node.componentId
    ? handlers.versionDetails[node.versionId]?.components.find(
        (item) => item.id === node.componentId
      )
    : undefined;
  if (node.componentId && !component) {
    return;
  }
  handlers.selectNode(node);
  switch (action) {
    case 'edit-identity':
      if (version.status === 'unpublished' && component) {
        handlers.openComponentIdentityDialog(version.id, component);
      }
      break;
    case 'edit':
      if (version.status !== 'unpublished') {
        return;
      }
      if (component) {
        handlers.openComponentEditDialog(version.id, component);
      } else {
        handlers.openEditVersionModal(version);
      }
      break;
    case 'delete':
      if (component) {
        if (version.status === 'unpublished') {
          handlers.openComponentDeleteDialog(version.id, component);
        }
      } else {
        handlers.openDeleteVersionModal(version);
      }
      break;
    case 'create-component':
      if (version.status === 'unpublished') {
        handlers.openComponentCreateDialog(version.id);
      }
      break;
    case 'fork':
      handlers.openForkModal(version);
      break;
    case 'preview':
      handlers.openPreviewDrawer(version.id);
      break;
    case 'publish':
      void handlers.handlePublish(version.id);
      break;
    case 'unpublish':
      void handlers.handleUnpublish(version.id);
      break;
  }
}
