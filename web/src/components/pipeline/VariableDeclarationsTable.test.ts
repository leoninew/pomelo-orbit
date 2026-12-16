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
    const headers = Array.from(root.querySelectorAll('thead th')).map((th) =>
      th.textContent?.trim()
    );
    expect(headers).toContain(i18n.global.t('variableDeclaration.value'));
    expect(headers).toContain(i18n.global.t('variableDeclaration.originalValue'));

    const globalRows = Array.from(root.querySelectorAll('tbody tr'));
    expect(globalRows).toHaveLength(2);
    expect(globalRows[0]?.className).toContain('bg-[var(--workspace-brand-soft)]/35');
    const firstCells = Array.from(globalRows[0]?.querySelectorAll('td') ?? []);
    expect(firstCells[0]?.textContent?.trim()).toBe('IMAGE_TAG');
    expect(firstCells[4]?.textContent?.trim()).toBe('v2');
    expect(firstCells[5]?.textContent?.trim()).toBe(
      `${i18n.global.t('variableDeclaration.originalTemplate')}：v1`
    );

    expect(globalRows[1]?.className).not.toContain('bg-[var(--workspace-brand-soft)]');
    const secondCells = Array.from(globalRows[1]?.querySelectorAll('td') ?? []);
    expect(secondCells[0]?.textContent?.trim()).toBe('repository_code');
    expect(secondCells[4]?.textContent?.trim()).toBe('demo');
    expect(secondCells[5]?.textContent?.trim()).toBe('-');

    const stageTab = root.querySelectorAll<HTMLButtonElement>('[role="tab"]')[1];
    stageTab?.click();
    await nextTick();

    const stageRow = root.querySelector('tbody tr');
    expect(stageRow?.className).toContain('bg-[var(--workspace-brand-soft)]/35');
    const stageCells = Array.from(stageRow?.querySelectorAll('td') ?? []);
    expect(stageCells[0]?.textContent?.trim()).toBe('working_dir');
    expect(stageCells[4]?.textContent?.trim()).toBe('web');
    expect(stageCells[5]?.textContent?.trim()).toBe(
      `${i18n.global.t('variableDeclaration.originalDefault')}：.`
    );
  });

  it('omits the original value column in readonly mode', async () => {
    const root = await mount(
      [
        {
          name: 'IMAGE_TAG',
          kind: 'pipeline_context',
          scope: 'global',
          editable: false,
          configuration: {
            description: '',
            value: 'v2',
            default: undefined,
            secret: false,
            editable: false,
          },
        },
      ],
      true
    );

    const headers = Array.from(root.querySelectorAll('thead th')).map((th) =>
      th.textContent?.trim()
    );
    expect(headers).toContain(i18n.global.t('variableDeclaration.value'));
    expect(headers).not.toContain(i18n.global.t('variableDeclaration.originalValue'));
  });
});
