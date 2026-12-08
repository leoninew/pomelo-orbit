export type AssistantScope = 'all' | 'ci' | 'cd';

const toolsetsByScope: Record<AssistantScope, string[]> = {
  all: [],
  ci: ['core', 'ci_config', 'ci_run'],
  cd: ['core', 'cd_config', 'cd_deploy', 'cd_ingress'],
};

export function toolsetsForScope(scope: AssistantScope): string[] {
  return [...toolsetsByScope[scope]];
}

export function asAssistantScope(value: unknown): AssistantScope | undefined {
  return value === 'all' || value === 'ci' || value === 'cd' ? value : undefined;
}

export function parseAssistantQuery(query: Record<string, unknown>) {
  return {
    scope: asAssistantScope(query.scope),
    readOnly: query.readonly === '1' || query.readonly === 'true',
    prompt: typeof query.prompt === 'string' ? query.prompt.trim() : '',
  };
}
