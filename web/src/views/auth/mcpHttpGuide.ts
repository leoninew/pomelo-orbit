import { getPublicUrl } from '@/config';

export const MCP_PAT_PLACEHOLDER = '<YOUR_PAT>';

function trimTrailingSlashes(value: string): string {
  return value.replace(/\/+$/, '');
}

function joinApiEndpointPath(basePath: string, endpointPath: string): string {
  const cleanBase = trimTrailingSlashes(basePath);
  if (
    (cleanBase === '/api' || cleanBase.endsWith('/api')) &&
    (endpointPath === '/api' || endpointPath.startsWith('/api/'))
  ) {
    return `${cleanBase}${endpointPath.slice('/api'.length)}`;
  }
  return `${cleanBase}${endpointPath}`;
}

export function resolveMcpHttpEndpointUrl(
  endpointPath: string,
  publicUrl: string = getPublicUrl(),
  origin: string = typeof window !== 'undefined' ? window.location.origin : ''
): string {
  const rawPath = endpointPath.trim();
  if (!rawPath) {
    return '';
  }
  const normalizedPath = trimTrailingSlashes(rawPath.startsWith('/') ? rawPath : `/${rawPath}`);
  const cleanPublicUrl = trimTrailingSlashes(publicUrl.trim());
  const cleanOrigin = trimTrailingSlashes(origin.trim());

  if (!cleanPublicUrl) {
    return cleanOrigin ? `${cleanOrigin}${normalizedPath}` : normalizedPath;
  }

  if (/^https?:\/\//i.test(cleanPublicUrl)) {
    const parsed = new URL(cleanPublicUrl);
    return `${parsed.origin}${joinApiEndpointPath(parsed.pathname, normalizedPath)}`;
  }

  const relativeBase = cleanPublicUrl.startsWith('/') ? cleanPublicUrl : `/${cleanPublicUrl}`;
  const joinedPath = joinApiEndpointPath(relativeBase, normalizedPath);
  return cleanOrigin ? `${cleanOrigin}${joinedPath}` : joinedPath;
}

export function buildMcpHttpClientConfig(endpointUrl: string): string {
  return JSON.stringify(
    {
      mcpServers: {
        'pomelo-orbit': {
          url: endpointUrl,
          headers: {
            Authorization: `Bearer ${MCP_PAT_PLACEHOLDER}`,
          },
        },
      },
    },
    null,
    2
  );
}
