export const endpointProtocolValues = ['http', 'tcp', 'udp'];
export const componentPullPolicyValues = ['always', 'missing', 'never'];
export const componentRestartPolicyValues = ['no', 'on-failure', 'always', 'unless-stopped'];
export const mountSourceTypeValues = ['directory', 'file', 'named_volume', 'controlled_file'];
export const dependencyConditionValues = [
  'service_started',
  'service_healthy',
  'service_completed_successfully',
];
export const healthcheckTestModeValues = ['CMD', 'CMD-SHELL'];
export const ulimitNameValues = ['memlock', 'nofile'];

export const componentNamePattern = /^[a-z][a-z0-9-]*$/;
export const controlledFileModePattern = /^0[0-7]{3}$/;
export const tmpfsModePattern = /^[0-7]{3,4}$/;
export const positiveIntegerPattern = /^[1-9]\d*$/;
export const minTmpfsSizeBytes = 1048576;
export const maxTmpfsSizeBytes = 8589934592;

export function endpointModeValues(protocol?: string): string[] {
  return protocol === 'http'
    ? ['internal', 'local', 'host', 'gateway']
    : ['internal', 'local', 'host'];
}

export function endpointRequiresListenPort(mode?: string): boolean {
  return mode === 'local' || mode === 'host';
}

export function endpointUsesGateway(protocol?: string, mode?: string): boolean {
  return protocol === 'http' && mode === 'gateway';
}
