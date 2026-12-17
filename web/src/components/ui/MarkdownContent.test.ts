// @vitest-environment happy-dom
import { createApp, h } from 'vue';
import { describe, expect, it } from 'vitest';
import MarkdownContent from '@/components/ui/MarkdownContent.vue';

function renderMarkdown(content: string) {
  const target = document.createElement('div');
  const app = createApp({
    render: () => h(MarkdownContent, { content }),
  });
  document.body.append(target);
  app.mount(target);
  return {
    target,
    cleanup: () => {
      app.unmount();
      target.remove();
    },
  };
}

describe('MarkdownContent', () => {
  it('renders safe Markdown while stripping forbidden tags and attributes', () => {
    const { target, cleanup } = renderMarkdown(
      '**Hello** <img src="x" onerror="alert(1)"><script>alert(1)</script><form><input><button>go</button></form><style>body{display:none}</style><svg></svg><iframe src="about:blank"></iframe><span style="color:red" data-secret="1">ok</span>'
    );

    try {
      expect(target.querySelector('strong')?.textContent).toBe('Hello');
      expect(target.querySelector('img')).toBeNull();
      expect(target.querySelector('script')).toBeNull();
      expect(target.querySelector('form')).toBeNull();
      expect(target.querySelector('input')).toBeNull();
      expect(target.querySelector('button')).toBeNull();
      expect(target.querySelector('style')).toBeNull();
      expect(target.querySelector('svg')).toBeNull();
      expect(target.querySelector('iframe')).toBeNull();
      const span = target.querySelector('span');
      expect(span?.textContent).toBe('ok');
      expect(span?.hasAttribute('style')).toBe(false);
      expect(span?.hasAttribute('data-secret')).toBe(false);
    } finally {
      cleanup();
    }
  });

  it('restricts links to http/https/mailto and hardens external links', () => {
    const { target, cleanup } = renderMarkdown(
      '[Docs](https://example.com/docs) [Mail](mailto:ops@example.com) [Bad](javascript:alert(1)) [Rel](/internal)'
    );

    try {
      const links = Array.from(target.querySelectorAll('a'));
      expect(links).toHaveLength(4);

      expect(links[0]?.getAttribute('href')).toBe('https://example.com/docs');
      expect(links[0]?.getAttribute('target')).toBe('_blank');
      expect(links[0]?.getAttribute('rel')).toBe('noopener noreferrer');

      expect(links[1]?.getAttribute('href')).toBe('mailto:ops@example.com');
      expect(links[1]?.hasAttribute('target')).toBe(false);
      expect(links[1]?.hasAttribute('rel')).toBe(false);

      expect(links[2]?.hasAttribute('href')).toBe(false);
      expect(links[3]?.hasAttribute('href')).toBe(false);
    } finally {
      cleanup();
    }
  });
});
