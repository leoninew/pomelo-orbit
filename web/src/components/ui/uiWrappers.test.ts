// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type SetupContext } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import AppCollapsible from './AppCollapsible.vue';
import AppDropdownMenu from './AppDropdownMenu.vue';
import AppDropdownMenuItem from './AppDropdownMenuItem.vue';
import AppDropdownMenuSeparator from './AppDropdownMenuSeparator.vue';
import AppNavigationMenu from './AppNavigationMenu.vue';
import AppSegmentedControl from './AppSegmentedControl.vue';
import AppStepper from './AppStepper.vue';
import AppSwitch from './AppSwitch.vue';
import AppTabs from './AppTabs.vue';
import AppToolbar from './AppToolbar.vue';
import AppToolbarButton from './AppToolbarButton.vue';

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('div', { role: 'toolbar', ...attrs }, slots.default?.()),
  ToolbarButton: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('button', { type: 'button', ...attrs }, slots.default?.()),
  SwitchRoot: (
    props: { modelValue?: boolean; 'model-value'?: boolean; disabled?: boolean },
    { attrs, slots }: SetupContext
  ) => {
    const checked = Boolean(props.modelValue ?? props['model-value']);
    return h(
      'button',
      {
        type: 'button',
        role: 'switch',
        'aria-checked': String(checked),
        disabled: Boolean(props.disabled),
        ...attrs,
        onClick: () => {
          const handler = attrs['onUpdate:modelValue'] as ((value: boolean) => void) | undefined;
          handler?.(!checked);
        },
      },
      slots.default?.()
    );
  },
  SwitchThumb: (_props: Record<string, unknown>, { attrs }: SetupContext) => h('span', attrs),
  TabsRoot: (props: { modelValue?: string }, { attrs, slots }: SetupContext) =>
    h('div', { 'data-tab-value': props.modelValue, ...attrs }, slots.default?.()),
  TabsList: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('div', { role: 'tablist', ...attrs }, slots.default?.()),
  TabsTrigger: (props: { value?: string; disabled?: boolean }, { attrs, slots }: SetupContext) =>
    h(
      'button',
      { type: 'button', 'data-trigger': props.value, disabled: Boolean(props.disabled), ...attrs },
      slots.default?.()
    ),
  TabsContent: (props: { value?: string }, { attrs, slots }: SetupContext) =>
    h('div', { 'data-content': props.value, ...attrs }, slots.default?.()),
  ToggleGroupRoot: (props: { modelValue?: string }, { attrs, slots }: SetupContext) =>
    h('div', { 'data-toggle': props.modelValue, ...attrs }, slots.default?.()),
  ToggleGroupItem: (props: { value?: string }, { attrs, slots }: SetupContext) =>
    h('button', { type: 'button', 'data-toggle-item': props.value, ...attrs }, slots.default?.()),
  StepperRoot: (props: { modelValue?: number }, { attrs, slots }: SetupContext) =>
    h('div', { 'data-step': String(props.modelValue), ...attrs }, slots.default?.()),
  StepperItem: (
    props: { step?: number; completed?: boolean; disabled?: boolean },
    { slots }: SetupContext
  ) =>
    h(
      'div',
      { 'data-step-item': String(props.step), 'data-completed': String(Boolean(props.completed)) },
      slots.default?.({ state: props.completed ? 'completed' : 'active' })
    ),
  StepperTrigger: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('button', { type: 'button', ...attrs }, slots.default?.()),
  StepperIndicator: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', slots.default?.()),
  StepperTitle: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', slots.default?.()),
  StepperDescription: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', slots.default?.()),
  StepperSeparator: (_props: Record<string, unknown>, { attrs }: SetupContext) => h('hr', attrs),
  CollapsibleRoot: (props: { open?: boolean }, { attrs, slots }: SetupContext) =>
    h('div', { 'data-open': String(Boolean(props.open)), ...attrs }, slots.default?.()),
  CollapsibleTrigger: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('button', { type: 'button', ...attrs }, slots.default?.()),
  CollapsibleContent: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('div', attrs, slots.default?.()),
  DropdownMenuRoot: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('div', attrs, slots.default?.()),
  DropdownMenuTrigger: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('button', { type: 'button', ...attrs }, slots.default?.()),
  DropdownMenuPortal: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', slots.default?.()),
  DropdownMenuContent: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('div', attrs, slots.default?.()),
  DropdownMenuItem: (props: { disabled?: boolean }, { attrs, slots }: SetupContext) =>
    h(
      'button',
      {
        type: 'button',
        disabled: Boolean(props.disabled),
        ...attrs,
        onClick: () => {
          const onSelect = attrs.onSelect as ((event: Event) => void) | undefined;
          onSelect?.(new Event('select'));
        },
      },
      slots.default?.()
    ),
  DropdownMenuSeparator: (_props: Record<string, unknown>, { attrs }: SetupContext) =>
    h('hr', attrs),
  NavigationMenuRoot: (props: { modelValue?: string }, { attrs, slots }: SetupContext) =>
    h('nav', { 'data-nav': props.modelValue, ...attrs }, slots.default?.()),
  NavigationMenuList: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('ul', attrs, slots.default?.()),
  NavigationMenuItem: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('li', attrs, slots.default?.()),
  NavigationMenuLink: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', slots.default?.()),
}));

function mountNode(render: () => ReturnType<typeof h>) {
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp({ render });
  app.mount(container);
  return {
    container,
    unmount: () => {
      app.unmount();
      container.remove();
    },
  };
}

describe('UI primitive wrappers', () => {
  it('forwards attrs, slots, and updates on AppToolbar, AppToolbarButton, and AppSwitch', async () => {
    const enabled = ref(false);
    const view = mountNode(() =>
      h(
        AppToolbar,
        { 'aria-label': 'Tools' },
        {
          default: () => [
            h(AppToolbarButton, { 'data-tool': '1' }, { default: () => 'Action' }),
            h(AppSwitch, {
              modelValue: enabled.value,
              'aria-label': 'Toggle',
              'onUpdate:modelValue': (value: boolean) => {
                enabled.value = value;
              },
            }),
          ],
        }
      )
    );

    expect(view.container.querySelector('[role="toolbar"]')?.getAttribute('aria-label')).toBe(
      'Tools'
    );
    expect(view.container.querySelector('[data-tool="1"]')?.textContent).toBe('Action');
    const toggle = view.container.querySelector('[role="switch"]') as HTMLButtonElement;
    expect(toggle.getAttribute('aria-checked')).toBe('false');
    toggle.click();
    await nextTick();
    expect(enabled.value).toBe(true);
    expect(toggle.getAttribute('aria-checked')).toBe('true');
    view.unmount();
  });

  it('renders AppTabs, AppSegmentedControl, AppStepper, AppCollapsible, AppDropdownMenu, and AppNavigationMenu', () => {
    const onSelect = vi.fn();
    const view = mountNode(() =>
      h('div', [
        h(
          AppTabs,
          {
            modelValue: 'a',
            items: [{ value: 'a', label: 'Tab A' }],
            scrollable: true,
          },
          { a: () => 'Body A' }
        ),
        h(
          AppSegmentedControl,
          {
            modelValue: 'card',
            items: [{ value: 'card', label: 'Card' }],
          },
          { card: () => 'Card View' }
        ),
        h(AppStepper, {
          modelValue: 1,
          progressStep: 2,
          items: [{ key: 's1', step: 1, title: 'Step 1', completed: true }],
        }),
        h(AppCollapsible, { open: true }, { trigger: () => 'Header', default: () => 'Expanded' }),
        h(
          AppDropdownMenu,
          {},
          {
            trigger: () => 'Menu',
            default: () => [
              h(AppDropdownMenuItem, { onSelect }, { default: () => 'Item 1' }),
              h(AppDropdownMenuSeparator),
            ],
          }
        ),
        h(
          AppNavigationMenu,
          {
            modelValue: 'home',
            items: [{ key: 'home', label: 'Home', to: '/p/1', active: true }],
          },
          { item: ({ item }: { item: { label: string } }) => h('a', item.label) }
        ),
      ])
    );

    expect(view.container.textContent).toContain('Tab A');
    expect(view.container.textContent).toContain('Body A');
    expect(view.container.textContent).toContain('Card View');
    expect(view.container.textContent).toContain('Step 1');
    expect(view.container.textContent).toContain('Expanded');
    expect(view.container.textContent).toContain('Home');
    const menuItem = Array.from(view.container.querySelectorAll('button')).find(
      (btn) => btn.textContent === 'Item 1'
    );
    menuItem?.click();
    expect(onSelect).toHaveBeenCalledTimes(1);
    view.unmount();
  });
});
