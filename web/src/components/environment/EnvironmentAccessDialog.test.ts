// @vitest-environment happy-dom
import { createApp, h, nextTick } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import EnvironmentAccessDialog from '@/components/environment/EnvironmentAccessDialog.vue';
import type { EnvironmentResp } from '@/gen/proto/orbit/v1/environment/environment';
import messages from '@/i18n/locales/zh-CN';

const baseEnvironment: EnvironmentResp = {
  id: '01JENV00000000000000000001',
  project_id: '01JPROJ0000000000000000001',
  code: 'demo',
  platform: 'linux',
  workspace_root: '/srv/orbit',
  target_revision: 1,
  current_node_id: 'node-a',
  local_display: {
    node_id: 'node-a',
    platform: 'windows',
    host: 'desktop',
    username: 'admin',
  },
  accesses: [
    {
      id: '01JACCESS00000000000000001',
      environment_id: '01JENV00000000000000000001',
      name: 'Existing SSH',
      target_type: 'ssh',
      ssh: {
        host: '10.0.0.2',
        port: 22,
        username: 'deploy',
        has_credential: true,
        host_key_fingerprint: '',
        host_identity_policy: 'negotiated',
      },
      target_may_be_shared: false,
      is_active_on_node: true,
      can_activate_on_node: true,
      needs_local_claim: false,
      revision: 1,
      created_at: '2026-12-15T00:00:00Z',
      updated_at: '2026-12-15T00:00:00Z',
    },
  ],
  created_at: '2026-12-15T00:00:00Z',
  updated_at: '2026-12-15T00:00:00Z',
};

function setInput(selector: string, value: string) {
  const input = document.body.querySelector<HTMLInputElement>(selector);
  if (!input) {
    throw new Error(`Input ${selector} not found`);
  }
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
}

describe('EnvironmentAccessDialog', () => {
  it('shows inline field validation errors, clears them on input, and emits create payload when valid', async () => {
    const onCreate = vi.fn();
    const target = document.createElement('div');
    const app = createApp(() =>
      h(EnvironmentAccessDialog, {
        open: true,
        environment: baseEnvironment,
        onCreate,
      })
    );
    app.use(createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': messages } }));
    document.body.append(target);
    app.mount(target);

    try {
      await nextTick();
      const confirmButton = Array.from(document.body.querySelectorAll('button')).find(
        (button) => button.textContent?.trim() === '确定'
      );
      if (!confirmButton) {
        throw new Error('Confirm button not found');
      }

      confirmButton.click();
      await nextTick();
      expect(onCreate).not.toHaveBeenCalled();
      expect(document.body.querySelector('#environment-access-name-error')?.textContent).toContain(
        '1-100'
      );
      expect(document.body.querySelector('#environment-access-host-error')).not.toBeNull();
      expect(document.body.querySelector('#environment-access-username-error')).not.toBeNull();

      setInput('#environment-access-name', 'Existing SSH');
      setInput('#environment-access-host', '10.0.0.9');
      setInput('#environment-access-username', 'ops');
      await nextTick();
      expect(document.body.querySelector('#environment-access-name-error')).toBeNull();

      confirmButton.click();
      await nextTick();
      expect(onCreate).not.toHaveBeenCalled();
      expect(document.body.querySelector('#environment-access-name-error')?.textContent).toContain(
        '已存在'
      );

      setInput('#environment-access-name', 'Office SSH');
      await nextTick();
      confirmButton.click();
      await nextTick();

      expect(onCreate).toHaveBeenCalledWith({
        name: 'Office SSH',
        target_type: 'ssh',
        activate: true,
        ssh: {
          host: '10.0.0.9',
          port: 22,
          username: 'ops',
          host_identity_policy: 'negotiated',
        },
      });
    } finally {
      app.unmount();
      target.remove();
    }
  });

  it('passes busy to AppDialog and blocks Escape close while submitting', async () => {
    const onUpdateOpen = vi.fn();
    const target = document.createElement('div');
    const app = createApp(() =>
      h(EnvironmentAccessDialog, {
        open: true,
        busy: true,
        environment: baseEnvironment,
        'onUpdate:open': onUpdateOpen,
      })
    );
    app.use(createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': messages } }));
    document.body.append(target);
    app.mount(target);

    try {
      await nextTick();
      const dialog = document.body.querySelector('[role="dialog"]');
      expect(dialog).not.toBeNull();
      dialog?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await nextTick();
      expect(onUpdateOpen).not.toHaveBeenCalled();

      const cancelButton = Array.from(document.body.querySelectorAll('button')).find(
        (button) => button.textContent?.trim() === '取消'
      );
      expect(cancelButton?.disabled).toBe(true);
    } finally {
      app.unmount();
      target.remove();
    }
  });
});
