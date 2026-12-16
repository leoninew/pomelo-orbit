// @vitest-environment happy-dom
import { createApp, h, nextTick } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import EnvironmentAccessTable from '@/components/environment/EnvironmentAccessTable.vue';
import type {
  EnvironmentAccessResp,
  EnvironmentResp,
} from '@/gen/proto/orbit/v1/environment/environment';
import messages from '@/i18n/locales/zh-CN';
import { formatTime } from '@/utils/time';

function buildEnvironment(accesses: EnvironmentAccessResp[]): EnvironmentResp {
  return {
    id: '01JENV00000000000000000001',
    project_id: '01JPROJ0000000000000000001',
    code: 'demo',
    platform: 'linux',
    workspace_root: '/srv/orbit',
    target_revision: 1,
    current_node_id: 'node-a',
    local_display: {
      node_id: 'node-a',
      platform: 'linux',
      host: 'host-a',
      username: 'orbit',
    },
    active_access_id: accesses.find((item) => item.is_active_on_node)?.id,
    accesses,
    created_at: '2026-12-15T00:00:00Z',
    updated_at: '2026-12-15T00:00:00Z',
  };
}

describe('EnvironmentAccessTable', () => {
  it('renders single-line access states, AppTableTime, and enforces local node activation and probe guards', async () => {
    const activeSshId = '01JACCESS00000000000000001';
    const otherLocalId = '01JACCESS00000000000000002';
    const unboundLocalId = '01JACCESS00000000000000003';
    const probeAt = '2026-12-15T08:30:00Z';

    const accesses: EnvironmentAccessResp[] = [
      {
        id: activeSshId,
        environment_id: '01JENV00000000000000000001',
        name: '内网 SSH',
        target_type: 'ssh',
        ssh: {
          host: '10.0.0.8',
          port: 2222,
          username: 'deploy',
          has_credential: true,
          host_key_fingerprint: 'SHA256:testfingerprint',
          host_identity_policy: 'stable',
        },
        target_may_be_shared: true,
        is_active_on_node: true,
        can_activate_on_node: true,
        needs_local_claim: false,
        revision: 1,
        last_probe_revision: 1,
        last_probe_status: 'succeeded',
        last_probe_at: probeAt,
        last_probe_diagnostic: 'Ready',
        created_at: '2026-12-15T00:00:00Z',
        updated_at: '2026-12-15T00:00:00Z',
      },
      {
        id: otherLocalId,
        environment_id: '01JENV00000000000000000001',
        name: 'B 机本机',
        target_type: 'local',
        local_node_id: 'node-b',
        ssh: undefined,
        target_may_be_shared: false,
        is_active_on_node: false,
        can_activate_on_node: false,
        needs_local_claim: false,
        revision: 1,
        created_at: '2026-12-15T00:00:00Z',
        updated_at: '2026-12-15T00:00:00Z',
      },
      {
        id: unboundLocalId,
        environment_id: '01JENV00000000000000000001',
        name: '存量本机',
        target_type: 'local',
        local_node_id: undefined,
        ssh: undefined,
        target_may_be_shared: false,
        is_active_on_node: false,
        can_activate_on_node: true,
        needs_local_claim: true,
        revision: 1,
        created_at: '2026-12-15T00:00:00Z',
        updated_at: '2026-12-15T00:00:00Z',
      },
    ];

    const onActivate = vi.fn();
    const onProbe = vi.fn();
    const onEdit = vi.fn();
    const onDelete = vi.fn();
    const target = document.createElement('div');
    const app = createApp({
      render: () =>
        h(EnvironmentAccessTable, {
          environment: buildEnvironment(accesses),
          onActivate,
          onProbe,
          onEdit,
          onDelete,
        }),
    });
    app.use(createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': messages } }));
    document.body.append(target);
    app.mount(target);

    try {
      const text = target.textContent || '';
      expect(text).toContain('内网 SSH');
      expect(text).toContain('deploy@10.0.0.8:2222');
      expect(text).toContain('已启用');
      expect(text).toContain('未启用');
      expect(text).toContain('待绑定');
      expect(text).toContain('通过');
      expect(text).toContain(formatTime(probeAt, 'YYYY-MM-DD'));

      const otherActivateBtn = target.querySelector<HTMLButtonElement>(
        `button[data-action="activate"][data-access-id="${otherLocalId}"]`
      );
      expect(otherActivateBtn?.disabled).toBe(true);
      expect(otherActivateBtn?.title).toContain('node-b');

      const otherProbeBtn = target.querySelector<HTMLButtonElement>(
        `button[data-action="probe"][data-access-id="${otherLocalId}"]`
      );
      expect(otherProbeBtn?.disabled).toBe(true);

      const claimBtn = target.querySelector<HTMLButtonElement>(
        `button[data-action="activate"][data-access-id="${unboundLocalId}"]`
      );
      expect(claimBtn?.disabled).toBe(false);
      expect(claimBtn?.textContent?.trim()).toBe('绑定启用');
      claimBtn?.click();
      await nextTick();
      expect(onActivate).toHaveBeenCalledWith(accesses[2]);

      const unboundProbeBtn = target.querySelector<HTMLButtonElement>(
        `button[data-action="probe"][data-access-id="${unboundLocalId}"]`
      );
      expect(unboundProbeBtn?.disabled).toBe(true);

      const sshProbeBtn = target.querySelector<HTMLButtonElement>(
        `button[data-action="probe"][data-access-id="${activeSshId}"]`
      );
      sshProbeBtn?.click();
      await nextTick();
      expect(onProbe).toHaveBeenCalledWith(accesses[0]);

      const sshMoreBtn = target.querySelector<HTMLButtonElement>(
        `button[data-action="more"][data-access-id="${activeSshId}"]`
      );
      expect(sshMoreBtn).not.toBeNull();

      const localDeleteBtn = target.querySelector<HTMLButtonElement>(
        `button[data-action="delete"][data-access-id="${otherLocalId}"]`
      );
      localDeleteBtn?.click();
      await nextTick();
      expect(onDelete).toHaveBeenCalledWith(accesses[1]);
    } finally {
      app.unmount();
      target.remove();
    }
  });
});
