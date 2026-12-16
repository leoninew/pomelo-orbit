// @vitest-environment happy-dom
import { createApp, h, nextTick, type App } from 'vue';
import { afterEach, describe, expect, it } from 'vitest';
import type { VariableResp } from '@/gen/proto/orbit/v1/common/common';
import i18n from '@/i18n';
import VariableDeclarationsTable from './VariableDeclarationsTable.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

async function mount(variables: VariableResp[], readonly = false) {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () => h(VariableDeclarationsTable, { variables, readonly, allowOverride: true }),
  }).use(i18n);
  app.mount(target);
  await nextTick();
  return target;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
});

describe('VariableDeclarationsTable', () => {
  it('highlights user-modified global and overridden stage variables with their original values', async () => {
    const variables: VariableResp[] = [
      {
        name: 'IMAGE_TAG',
        kind: 'pipeline_context',
        scope: 'global',
        editable: true,
        configuration: {
          description: '',
          value: 'v2',
          default: undefined,
          secret: false,
          editable: true,
        },
        template_configuration: {
          description: '',
          value: 'v1',
          default: undefined,
          secret: false,
          editable: false,
        },
      },
      {
        name: 'repository_code',
        kind: 'repository_context',
        scope: 'global',
        editable: false,
        configuration: {
          description: '',
          value: 'demo',
          default: undefined,
          secret: false,
          editable: false,
        },
      },
      {
        name: 'working_dir',
        kind: 'pipeline_context',
        scope: 'stage',
        editable: true,
        stage_binding: { stage_id: 'stage-1', stage_name: 'build' },
        configuration: {
          description: '',
          value: undefined,
          default: '.',
          secret: false,
          editable: false,
        },
        stage_override: {
          description: '',
          value: 'web',
          default: undefined,
          secret: false,
          editable: true,
        },
      },
    ];

    const root = await mount(variables);
    const globalRows = Array.from(root.querySelectorAll('tbody tr'));
    expect(globalRows).toHaveLength(2);
    expect(globalRows[0]?.className).toContain('bg-[var(--workspace-brand-soft)]/35');
    expect(globalRows[0]?.textContent).toContain(i18n.global.t('variableDeclaration.modified'));
    expect(globalRows[0]?.textContent).toContain('v2');
    expect(globalRows[0]?.textContent).toContain(
      `${i18n.global.t('variableDeclaration.originalTemplate')}：`
    );
    expect(globalRows[0]?.textContent).toContain('v1');

    expect(globalRows[1]?.className).not.toContain('bg-[var(--workspace-brand-soft)]');
    expect(globalRows[1]?.textContent).not.toContain(i18n.global.t('variableDeclaration.modified'));

    const stageTab = root.querySelectorAll<HTMLButtonElement>('[role="tab"]')[1];
    stageTab?.click();
    await nextTick();

    const stageRow = root.querySelector('tbody tr');
    expect(stageRow?.className).toContain('bg-[var(--workspace-brand-soft)]/35');
    expect(stageRow?.textContent).toContain(i18n.global.t('variableDeclaration.overridden'));
    expect(stageRow?.textContent).toContain('web');
    expect(stageRow?.textContent).toContain(
      `${i18n.global.t('variableDeclaration.originalDefault')}：`
    );
    expect(stageRow?.textContent).toContain('.');
  });
});
