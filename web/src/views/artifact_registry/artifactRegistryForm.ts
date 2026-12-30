import type {
  ArtifactRegistryCreateReq,
  ArtifactRegistryUpdateReq,
} from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';

export interface ArtifactRegistryFormValue {
  name: string;
  host: string;
  namespace: string;
  push_credential_id: string;
  pull_credential_id: string;
}

export type ArtifactRegistryFormErrors = Partial<Record<keyof ArtifactRegistryFormValue, string>>;

const registryHost = /^(\[[a-f\d:.]+\]|[a-z\d.-]+)(?::(\d+))?$/i;
const hostnamePart = /^[a-z\d](?:[a-z\d-]{0,61}[a-z\d])?$/i;
const namespacePart = /^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$/;
const numericHost = /^[\d.]+$/;

function isValidIPv4(value: string): boolean {
  const parts = value.split('.');
  if (parts.length !== 4) {
    return false;
  }
  return parts.every((part) => {
    if (!/^\d{1,3}$/.test(part) || (part.length > 1 && part.startsWith('0'))) {
      return false;
    }
    const num = Number(part);
    return num >= 0 && num <= 255;
  });
}

function isRegistryHost(value: string): boolean {
  const match = registryHost.exec(value);
  if (!match || value.length > 255) {
    return false;
  }
  const [, hostname, port] = match;
  if (!hostname) {
    return false;
  }
  if (port !== undefined) {
    if (port.startsWith('0')) {
      return false;
    }
    const parsedPort = Number(port);
    if (parsedPort < 1 || parsedPort > 65535) {
      return false;
    }
  }
  if (hostname.startsWith('[')) {
    return URL.canParse(`http://${hostname}`);
  }
  if (numericHost.test(hostname)) {
    return isValidIPv4(hostname);
  }
  return (
    (hostname.toLowerCase() === 'localhost' || Boolean(port) || hostname.includes('.')) &&
    hostname.length <= 253 &&
    hostname.split('.').every((part) => hostnamePart.test(part))
  );
}

export function validateArtifactRegistryForm(
  form: ArtifactRegistryFormValue,
  t: (key: string) => string = (key) => key
) {
  const value: ArtifactRegistryFormValue = {
    name: form.name.trim(),
    host: form.host.trim(),
    namespace: form.namespace.trim(),
    push_credential_id: form.push_credential_id.trim(),
    pull_credential_id: form.pull_credential_id.trim(),
  };
  const errors: ArtifactRegistryFormErrors = {};
  if (!value.name) {
    errors.name = t('artifactRegistry.validation.nameRequired');
  } else if ([...value.name].length > 255) {
    errors.name = t('artifactRegistry.validation.nameTooLong');
  }
  if (!value.host) {
    errors.host = t('artifactRegistry.validation.hostRequired');
  } else if (!isRegistryHost(value.host)) {
    errors.host = t('artifactRegistry.validation.hostInvalid');
  }
  if (
    value.namespace &&
    (value.namespace.length > 255 ||
      !value.namespace.split('/').every((part) => namespacePart.test(part)))
  ) {
    errors.namespace = t('artifactRegistry.validation.namespaceInvalid');
  }
  return Object.keys(errors).length ? { ok: false as const, errors } : { ok: true as const, value };
}

export function toArtifactRegistryCreateReq(
  value: ArtifactRegistryFormValue
): ArtifactRegistryCreateReq {
  return {
    name: value.name,
    host: value.host,
    namespace: value.namespace,
    push_credential_id: value.push_credential_id || undefined,
    pull_credential_id: value.pull_credential_id || undefined,
  };
}

export function toArtifactRegistryUpdateReq(
  value: ArtifactRegistryFormValue
): ArtifactRegistryUpdateReq {
  return {
    name: value.name,
    host: value.host,
    namespace: value.namespace,
    // Empty strings explicitly clear credentials on update.
    push_credential_id: value.push_credential_id,
    pull_credential_id: value.pull_credential_id,
  };
}
