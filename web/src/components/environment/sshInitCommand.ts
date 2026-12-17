import { buildLinuxSshInitializationCommand } from '@/utils/linuxSshCommand';
import { buildSshKeyComment } from '@/utils/sshKeyComment';
import { buildWindowsSshInitializationCommand } from '@/utils/windowsSshCommand';

export type SshInitializationCommandInput = {
  platform: string;
  host: string;
  port: number;
  username: string;
  workspaceRoot: string;
  publicKey: string;
  keyCreatedAt: string | undefined;
  site: string;
  sourceHost: string | undefined;
  projectName: string | null;
  projectId: string;
  environmentId: string;
};

export type SshInitializationCommandResult =
  { ok: true; command: string } | { ok: false; reason: 'metadata_missing' };

export function buildSshInitializationCommand(
  input: SshInitializationCommandInput
): SshInitializationCommandResult {
  const keyComment = buildSshKeyComment({
    keyCreatedAt: input.keyCreatedAt,
    site: input.site,
    sourceHost: input.sourceHost,
    projectName: input.projectName,
    projectId: input.projectId,
    environmentId: input.environmentId,
  });
  if (!keyComment) {
    return { ok: false, reason: 'metadata_missing' };
  }
  const command =
    input.platform === 'windows'
      ? buildWindowsSshInitializationCommand({
          host: input.host,
          port: input.port,
          username: input.username,
          workspaceRoot: input.workspaceRoot,
          publicKey: input.publicKey,
          keyComment,
        })
      : buildLinuxSshInitializationCommand({
          username: input.username,
          workspaceRoot: input.workspaceRoot,
          publicKey: input.publicKey,
          keyComment,
        });
  return { ok: true, command };
}
