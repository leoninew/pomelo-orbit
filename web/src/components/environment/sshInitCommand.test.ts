import { describe, expect, it } from 'vitest';
import { buildSshInitializationCommand } from '@/components/environment/sshInitCommand';

const baseInput = {
  platform: 'linux',
  host: '192.0.2.10',
  port: 2222,
  username: 'deploy',
  workspaceRoot: '/srv/orbit',
  publicKey: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestKey orbit@example',
  keyCreatedAt: '2026-12-16T00:00:00Z',
  site: 'https://orbit.example.test',
  sourceHost: 'control-plane-1',
  projectName: 'Demo Project',
  projectId: '01JPROJ0000000000000000001',
  environmentId: '01JENV00000000000000000001',
};

describe('sshInitCommand', () => {
  it('builds a Linux SSH initialization command with key comment metadata', () => {
    const result = buildSshInitializationCommand(baseInput);
    expect(result.ok).toBe(true);
    if (result.ok) {
      expect(result.command).toContain("ORBIT_SSH_KEY='ssh-ed25519");
      expect(result.command).toContain('# Pomelo Orbit | ');
      expect(result.command).toContain("workspace_root='/srv/orbit'");
    }
  });

  it('builds a Windows PowerShell SSH initialization command for windows environments', () => {
    const result = buildSshInitializationCommand({
      ...baseInput,
      platform: 'windows',
      workspaceRoot: 'D:\\orbit',
    });
    expect(result.ok).toBe(true);
    if (result.ok) {
      expect(result.command).toContain("Write-Host 'Target deploy@192.0.2.10:2222'");
      expect(result.command).toContain("$workspace = 'D:\\orbit'");
      expect(result.command).toContain('# Pomelo Orbit | ');
    }
  });

  it('returns metadata_missing when keyCreatedAt or sourceHost is absent', () => {
    expect(buildSshInitializationCommand({ ...baseInput, keyCreatedAt: '' })).toEqual({
      ok: false,
      reason: 'metadata_missing',
    });
    expect(buildSshInitializationCommand({ ...baseInput, sourceHost: '   ' })).toEqual({
      ok: false,
      reason: 'metadata_missing',
    });
  });
});
