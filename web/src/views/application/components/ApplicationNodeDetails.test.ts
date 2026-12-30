// @vitest-environment happy-dom
import { createApp, h, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it } from 'vitest';
import type { VersionComponentResp, VersionResp } from '@/gen/proto/orbit/v1/application/version';
import i18n from '@/i18n';
import ApplicationNodeDetails from './ApplicationNodeDetails.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleVersion(): VersionResp {
  return {
    id: 'ver-1',
    application_id: 'app-1',
    label: 'v1.0.0',
    status: 'unpublished',
    components: [],
    component_summary: '',
    created_at: '2026-12-30T00:00:00Z',
    updated_at: '2026-12-30T00:00:00Z',
  };
}

function sampleComponent(overrides: Partial<VersionComponentResp> = {}): VersionComponentResp {
  return {
    id: 'comp-1',
    version_id: 'ver-1',
    name: 'api',
    image: 'registry.example.com/team/api:v1',
    entrypoint: '',
    command: '',
    pull_policy: 'missing',
    restart_policy: 'unless-stopped',
    env: [],
    endpoints: [],
    mounts: [],
    dependencies: [],
    healthcheck: undefined,
    resources: undefined,
    tmpfs: [],
    ulimits: [],
    devices: [],
    group_add: [],
    artifact_id: 'art-1',
    artifact_image_ref: 'registry.example.com/team/api:v1',
    artifact_registry_name: '',
    artifact_registry_host: '',
    artifact_registry_namespace: '',
    created_at: '2026-12-30T00:00:00Z',
    updated_at: '2026-12-30T00:00:00Z',
    ...overrides,
  };
}

function mountDetails(component: VersionComponentResp) {
  const capturedLinks: Array<{ to: unknown; text: string }> = [];
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(ApplicationNodeDetails, {
        projectId: 'proj-1',
        version: sampleVersion(),
        component,
        editable: false,
        busy: false,
      }),
  })
    .use(i18n)
    .component('RouterLink', (props: { to: unknown }, { slots }: { slots: Slots }) => {
      const content = slots.default?.();
      capturedLinks.push({ to: props.to, text: String(content?.[0]?.children ?? '') });
      return h('a', { href: '#' }, content);
    });
  app.mount(target);
  return capturedLinks;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
});

describe('ApplicationNodeDetails artifact link scope', () => {
  it('adds scope=shared when component is bound to an artifact registry', () => {
    const links = mountDetails(
      sampleComponent({
        artifact_registry_id: 'reg-1',
        artifact_registry_name: 'Primary Registry',
      })
    );
    const artifactLink = links.find((link) => link.text === 'registry.example.com/team/api:v1');
    expect(artifactLink?.to).toEqual({
      path: '/p/proj-1/artifact/art-1',
      query: { scope: 'shared' },
    });
  });

  it('omits scope query for local artifacts without an artifact registry', () => {
    const links = mountDetails(
      sampleComponent({
        artifact_registry_id: undefined,
        image: 'local/api:v1',
        artifact_image_ref: 'local/api:v1',
      })
    );
    const artifactLink = links.find((link) => link.text === 'local/api:v1');
    expect(artifactLink?.to).toEqual({
      path: '/p/proj-1/artifact/art-1',
      query: undefined,
    });
  });
});
