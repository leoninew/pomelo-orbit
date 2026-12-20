/**
 * Build a project-scoped frontend path under `/p/:projectId`.
 */
export function projectPath(projectId: string, subPath = ''): string {
  const encodedProjectId = encodeURIComponent(projectId);
  if (!subPath || subPath === '/') {
    return `/p/${encodedProjectId}`;
  }
  const normalizedSubPath = subPath.startsWith('/') ? subPath : `/${subPath}`;
  return `/p/${encodedProjectId}${normalizedSubPath}`;
}

/**
 * Return whether a path targets the project initialization wizard.
 */
export function isProjectInitializationPath(path: string): boolean {
  return /^\/project\/[^/]+\/initialization\/?$/.test(path);
}

/**
 * Strip the `/p/:projectId` prefix from a path. Returns `null` when the path is
 * not project-scoped or contains an invalid URI encoding in `:projectId`.
 */
export function stripProjectPrefix(path: string): { projectId: string; subPath: string } | null {
  const match = /^\/p\/([^/]+)(\/.*)?$/.exec(path);
  if (!match) {
    return null;
  }
  const rawProjectId = match[1];
  if (!rawProjectId) {
    return null;
  }
  let projectId: string;
  try {
    projectId = decodeURIComponent(rawProjectId);
  } catch {
    return null;
  }
  if (!projectId) {
    return null;
  }
  return {
    projectId,
    subPath: match[2] || '/',
  };
}
