import { describe, expect, it } from 'vitest';
import { parseAssistantQuery, toolsetsForScope } from './assistantScope';

describe('assistant scope', () => {
  it('converts the three scopes to the assistant toolset contract', () => {
    expect(toolsetsForScope('all')).toEqual([]);
    expect(toolsetsForScope('ci')).toEqual(['core', 'ci_config', 'ci_run']);
    expect(toolsetsForScope('cd')).toEqual(['core', 'cd_config', 'cd_deploy', 'cd_ingress']);
  });

  it.each(['1', 'true'])('reads the investigation context for readonly=%s', (readonly) => {
    expect(parseAssistantQuery({ scope: 'ci', readonly, prompt: ' Investigate run 123 ' })).toEqual(
      {
        scope: 'ci',
        readOnly: true,
        prompt: 'Investigate run 123',
      }
    );
  });

  it('ignores invalid and repeated query values', () => {
    expect(
      parseAssistantQuery({ scope: 'unknown', readonly: ['true'], prompt: ['query'] })
    ).toEqual({
      scope: undefined,
      readOnly: false,
      prompt: '',
    });
  });
});
