import type { ArtifactRegistryCreateReq } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';

export type ArtifactRegistryFormErrors = Partial<Record<keyof ArtifactRegistryCreateReq, string>>;

const registryHost = /^(\[[a-f\d:.]+\]|[a-z\d.-]+)(?::(\d+))?$/i;
const hostnamePart = /^[a-z\d](?:[a-z\d-]{0,61}[a-z\d])?$/i;
const namespacePart = /^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$/;

function isRegistryHost(value: string) {
  const match = registryHost.exec(value);
  if (!match || value.length > 255) {
    return false;
  }
  const [, hostname, port] = match;
  if (port && (Number(port) < 1 || Number(port) > 65535)) {
    return false;
  }
  return hostname.startsWith('[')
    ? URL.canParse(`http://${hostname}`)
    : (hostname === 'localhost' || Boolean(port) || hostname.includes('.')) &&
        hostname.length <= 253 &&
        hostname.split('.').every((part) => hostnamePart.test(part));
}

export function validateArtifactRegistryForm(form: ArtifactRegistryCreateReq) {
  const value = {
    name: form.name.trim(),
    host: form.host.trim(),
    namespace: form.namespace.trim(),
    credential_id: form.credential_id,
  };
  const errors: ArtifactRegistryFormErrors = {};
  if (!value.name) {
    errors.name = '请输入名称';
  } else if ([...value.name].length > 255) {
    errors.name = '名称不能超过 255 个字符';
  }
  if (!value.host) {
    errors.host = '请输入 Registry 主机';
  } else if (!isRegistryHost(value.host)) {
    errors.host = '请输入完整域名、IP 或带端口的主机名，不含协议或路径；端口范围为 1–65535';
  }
  if (
    value.namespace &&
    (value.namespace.length > 255 ||
      !value.namespace.split('/').every((part) => namespacePart.test(part)))
  ) {
    errors.namespace = '请输入有效的镜像命名空间，例如 team/backend';
  }
  if (!value.credential_id) {
    errors.credential_id = '请选择推送凭据';
  }
  return Object.keys(errors).length ? { ok: false as const, errors } : { ok: true as const, value };
}
