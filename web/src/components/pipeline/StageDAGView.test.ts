// @vitest-environment happy-dom
import { createApp, h, nextTick, type App } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const { fitViewMock, updateNodeDataMock } = vi.hoisted(() => ({
  fitViewMock: vi.fn(),
  updateNodeDataMock: vi.fn(),
}));

vi.mock('@vue-flow/core', () => ({
  useVueFlow: () => ({
    fitView: fitViewMock,
    updateNodeData: updateNodeDataMock,
  }),
  VueFlow: () => h('div', { 'data-test': 'vue-flow' }),
}));

vi.mock('@vue-flow/background', () => ({
  Background: () => null,
}));

vi.mock('@vue-flow/controls', () => ({
  Controls: () => null,
}));

import StageDAGView from './StageDAGView.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe('StageDAGView', () => {
  it('clears pending layout timer on unmount so fitView is not called after teardown', async () => {
    target = document.createElement('div');
    document.body.append(target);
    app = createApp({
      render: () =>
        h(StageDAGView, {
          stages: [
            {
              id: 'stage-1',
              name: 'Build',
              image: 'golang:1.25',
              depends_on: [],
            },
          ],
        }),
    });
    app.mount(target);
    await nextTick();
    await nextTick();

    app.unmount();
    app = undefined;

    vi.advanceTimersByTime(300);
    expect(fitViewMock).not.toHaveBeenCalled();
    expect(updateNodeDataMock).not.toHaveBeenCalled();
  });
});
