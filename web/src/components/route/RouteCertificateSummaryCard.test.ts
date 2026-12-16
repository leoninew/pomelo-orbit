// @vitest-environment happy-dom
import { createApp, h, nextTick, ref } from 'vue';
import { describe, expect, it } from 'vitest';
import { createI18n } from 'vue-i18n';
import type { RouteCertificateSummaryResp } from '@/gen/proto/orbit/v1/route/route';
import messages from '@/i18n/locales/zh-CN';
import { formatTime } from '@/utils/time';
import RouteCertificateSummaryCard from './RouteCertificateSummaryCard.vue';

describe('RouteCertificateSummaryCard', () => {
  it('renders certificate details, warning badges, and optional issuer across detail and compact modes', async () => {
    const notAfter = '2026-12-31T00:00:00Z';
    const summary = ref<RouteCertificateSummaryResp>({
      subject: 'CN=api.example.com',
      dns_names: ['api.example.com', '*.example.com'],
      issuer: "Let's Encrypt",
      not_before: '2026-10-01T00:00:00Z',
      not_after: notAfter,
      expired: true,
      matches_domain: false,
    });
    const compact = ref(false);
    const showIssuer = ref(true);

    const target = document.createElement('div');
    const app = createApp({
      render: () =>
        h(RouteCertificateSummaryCard, {
          summary: summary.value,
          compact: compact.value,
          showIssuer: showIssuer.value,
        }),
    });
    app.use(createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': messages } }));
    document.body.append(target);
    app.mount(target);

    try {
      const detailText = target.textContent || '';
      expect(detailText).toContain('api.example.com, *.example.com');
      expect(detailText).toContain(formatTime(notAfter));
      expect(detailText).toContain("Let's Encrypt");
      expect(detailText).toContain(messages.route.certSummary.expired);
      expect(detailText).toContain(messages.route.certSummary.domainMismatch);

      compact.value = true;
      showIssuer.value = false;
      summary.value = {
        ...summary.value,
        dns_names: [],
        expired: false,
        matches_domain: true,
      };
      await nextTick();

      const compactText = target.textContent || '';
      expect(compactText).toContain('-');
      expect(compactText).not.toContain("Let's Encrypt");
      expect(compactText).not.toContain(messages.route.certSummary.expired);
      expect(compactText).not.toContain(messages.route.certSummary.domainMismatch);
    } finally {
      app.unmount();
      target.remove();
    }
  });
});
