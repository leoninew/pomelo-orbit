<template>
  <!-- eslint-disable-next-line vue/no-v-html -->
  <div class="markdown-content" v-html="html" />
</template>

<script setup lang="ts">
  import domPurify from 'dompurify';
  import { marked } from 'marked';
  import { computed } from 'vue';

  const ALLOWED_TAGS = [
    'p',
    'br',
    'strong',
    'em',
    'del',
    's',
    'code',
    'pre',
    'blockquote',
    'ul',
    'ol',
    'li',
    'h1',
    'h2',
    'h3',
    'h4',
    'h5',
    'h6',
    'hr',
    'a',
    'table',
    'thead',
    'tbody',
    'tfoot',
    'tr',
    'th',
    'td',
    'span',
    'div',
  ];

  const ALLOWED_ATTR = ['href', 'title', 'colspan', 'rowspan', 'align'];
  const FORBID_TAGS = [
    'form',
    'input',
    'button',
    'select',
    'textarea',
    'style',
    'img',
    'svg',
    'math',
    'iframe',
    'object',
    'embed',
  ];
  const FORBID_ATTR = ['style'];
  const ALLOWED_TAGS_SET = new Set(ALLOWED_TAGS);
  const ALLOWED_ATTR_SET = new Set(ALLOWED_ATTR);
  const ALLOWED_LINK_PROTOCOLS = new Set(['http:', 'https:', 'mailto:']);

  function parseAllowedProtocol(href: string): string | null {
    if (!/^[a-zA-Z][a-zA-Z\d+\-.]*:/.test(href)) {
      return null;
    }
    try {
      const parsed = new URL(href);
      return ALLOWED_LINK_PROTOCOLS.has(parsed.protocol) ? parsed.protocol : null;
    } catch {
      return null;
    }
  }

  function sanitizeMarkdown(content: string): string {
    if (typeof document === 'undefined') {
      return '';
    }
    const rawHtml = marked.parse(content, { async: false, breaks: true, gfm: true });
    const fragment = domPurify.sanitize(rawHtml, {
      ALLOWED_TAGS,
      ALLOWED_ATTR,
      FORBID_TAGS,
      FORBID_ATTR,
      ALLOW_DATA_ATTR: false,
      RETURN_DOM_FRAGMENT: true,
    });

    for (const element of Array.from(fragment.querySelectorAll('*'))) {
      const tag = element.tagName.toLowerCase();
      if (!ALLOWED_TAGS_SET.has(tag)) {
        element.remove();
        continue;
      }
      for (const attr of Array.from(element.attributes)) {
        if (!ALLOWED_ATTR_SET.has(attr.name.toLowerCase())) {
          element.removeAttribute(attr.name);
        }
      }
      if (tag === 'a') {
        const href = element.getAttribute('href')?.trim() ?? '';
        const protocol = parseAllowedProtocol(href);
        if (!protocol) {
          element.removeAttribute('href');
          element.removeAttribute('target');
          element.removeAttribute('rel');
          continue;
        }
        element.setAttribute('href', href);
        if (protocol === 'http:' || protocol === 'https:') {
          element.setAttribute('target', '_blank');
          element.setAttribute('rel', 'noopener noreferrer');
        } else {
          element.removeAttribute('target');
          element.removeAttribute('rel');
        }
      }
    }

    const wrapper = document.createElement('div');
    wrapper.appendChild(fragment);
    return wrapper.innerHTML;
  }

  const props = defineProps<{ content: string }>();
  const html = computed(() => sanitizeMarkdown(props.content));
</script>

<style scoped>
  .markdown-content :deep(p) {
    margin: 0;
    white-space: pre-wrap;
  }

  .markdown-content :deep(p + p),
  .markdown-content :deep(ul),
  .markdown-content :deep(ol),
  .markdown-content :deep(pre),
  .markdown-content :deep(table) {
    margin-top: 0.75rem;
  }

  .markdown-content :deep(ul),
  .markdown-content :deep(ol) {
    margin-bottom: 0;
    padding-left: 1.25rem;
  }

  .markdown-content :deep(ul) {
    list-style-type: disc;
  }

  .markdown-content :deep(ol) {
    list-style-type: decimal;
  }

  .markdown-content :deep(a) {
    color: var(--workspace-brand-ink);
    text-decoration: underline;
    text-underline-offset: 0.25rem;
  }

  .markdown-content :deep(code) {
    overflow-wrap: anywhere;
    border-radius: 0.25rem;
    background: var(--orbit-chip-bg);
    padding: 0.125rem 0.25rem;
    font-family:
      'JetBrains Mono', 'Cascadia Code', Consolas, ui-monospace, SFMono-Regular, Menlo, Monaco,
      monospace;
    font-size: 0.75rem;
    line-height: 1.25rem;
  }

  .markdown-content :deep(pre) {
    max-width: 100%;
    overflow-x: auto;
    border: 1px solid hsl(var(--border));
    border-radius: 0.375rem;
    background: hsl(var(--background));
    padding: 0.75rem;
  }

  .markdown-content :deep(pre code) {
    white-space: pre-wrap;
    background: transparent;
    padding: 0;
  }

  .markdown-content :deep(table) {
    width: 100%;
    table-layout: fixed;
    border-collapse: collapse;
    font-size: 0.875rem;
    line-height: 1.375rem;
    text-align: left;
  }

  .markdown-content :deep(th) {
    border: 1px solid hsl(var(--border));
    background: transparent;
    padding: 0.375rem 0.5rem;
    vertical-align: top;
    color: hsl(var(--foreground));
    font-weight: 400;
  }

  .markdown-content :deep(td) {
    overflow-wrap: break-word;
    border: 1px solid hsl(var(--border));
    padding: 0.375rem 0.5rem;
    vertical-align: top;
  }
</style>
