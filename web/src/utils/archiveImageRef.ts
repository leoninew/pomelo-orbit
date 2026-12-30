export function archiveImageRef(
  host: string,
  namespace: string | undefined,
  imageName: string,
  tag: string
): string {
  let registryHost = host.toLowerCase();
  if (registryHost === 'index.docker.io') {
    registryHost = 'docker.io';
  }
  let path = namespace ? `${namespace}/${imageName}` : imageName;
  if (registryHost === 'docker.io' && !path.includes('/')) {
    path = `library/${path}`;
  }
  return `${registryHost}/${path}:${tag}`;
}
