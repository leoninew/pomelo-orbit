import { describe, expect, it } from 'vitest';
import type { ConfigItemResp } from '@/gen/proto/orbit/v1/settings/settings';
import {
  buildSettingsUpdatePayload,
  createSettingDraft,
  displayConfigValue,
  hasDisplayableSecret,
  isAbortError,
  isDraftDirty,
  isRevisionConflictError,
  isValidGoDuration,
  parseSettingDraftValue,
} from './settingsForm';

function makeItem(overrides: Partial<ConfigItemResp> = {}): ConfigItemResp {
  return {
    key: 'server.port',
    value: 8080,
    default: 8080,
    is_overridden: false,
    secret: false,
    description: 'Server port',
    override_value: undefined,
    next_value: undefined,
    type: 'integer',
    pending_restart: false,
    value_source: 'default',
    default_source: 'default',
    next_source: 'default',
    next_value_known: true,
    ...overrides,
  };
}

describe('settingsForm', () => {
  it('minimizes secrets on draft creation and avoids masking empty secrets', () => {
    const secretItem = makeItem({
      key: 'security.secret_key',
      type: 'string',
      secret: true,
      value: 'super-secret',
      default: '',
    });
    const draft = createSettingDraft(secretItem);
    expect(draft).toEqual({ text: '', initialText: '', secret: true });
    expect(isDraftDirty(secretItem, draft)).toBe(false);
    expect(isDraftDirty(secretItem, { ...draft, text: 'new-secret' })).toBe(true);

    expect(hasDisplayableSecret('')).toBe(false);
    expect(hasDisplayableSecret(null)).toBe(false);
    expect(hasDisplayableSecret('super-secret')).toBe(true);
    expect(displayConfigValue('', 'Unknown')).toBe('""');
    expect(displayConfigValue(undefined, 'Unknown')).toBe('Unknown');
  });

  it('validates boolean, integer, duration, and string_list drafts strictly', () => {
    const boolItem = makeItem({ key: 'feature.enabled', type: 'boolean', value: true });
    expect(
      parseSettingDraftValue(boolItem, { text: 'true', initialText: 'false', secret: false })
    ).toEqual({
      ok: true,
      value: true,
    });
    expect(
      parseSettingDraftValue(boolItem, { text: '', initialText: 'true', secret: false })
    ).toEqual({
      ok: false,
      errorKey: 'booleanRequired',
    });

    const intItem = makeItem({ key: 'server.port', type: 'integer', value: 8080 });
    expect(
      parseSettingDraftValue(intItem, { text: ' 9090 ', initialText: '8080', secret: false })
    ).toEqual({
      ok: true,
      value: 9090,
    });
    for (const bad of ['', '1.5', '1e3', '99999999999999999999']) {
      expect(
        parseSettingDraftValue(intItem, { text: bad, initialText: '8080', secret: false })
      ).toEqual({
        ok: false,
        errorKey: 'integerRequired',
      });
    }

    const durItem = makeItem({ key: 'http.timeout', type: 'duration', value: '30s' });
    for (const ok of ['0', '30s', '5m', '1h30m', '500ms', '2.5s']) {
      expect(isValidGoDuration(ok)).toBe(true);
      expect(
        parseSettingDraftValue(durItem, { text: ok, initialText: '30s', secret: false })
      ).toEqual({
        ok: true,
        value: ok,
      });
    }
    for (const bad of ['', '10', '1d', 'abc', '10sec']) {
      expect(isValidGoDuration(bad)).toBe(false);
      expect(
        parseSettingDraftValue(durItem, { text: bad, initialText: '30s', secret: false })
      ).toEqual({
        ok: false,
        errorKey: 'durationInvalid',
      });
    }

    const listItem = makeItem({ key: 'cors.origins', type: 'string_list', value: ['a'] });
    expect(
      parseSettingDraftValue(listItem, { text: 'a\r\nb\rc', initialText: 'a', secret: false })
    ).toEqual({
      ok: true,
      value: ['a', 'b', 'c'],
    });
    expect(isDraftDirty(listItem, { text: 'a\r\nb', initialText: 'a\nb', secret: false })).toBe(
      false
    );
  });

  it('tracks dirty drafts, skips unchanged entries, and never overlaps updates and resetKeys', () => {
    const port = makeItem({ key: 'server.port', type: 'integer', value: 8080, default: 8080 });
    const host = makeItem({
      key: 'server.host',
      type: 'string',
      value: '0.0.0.0',
      default: '0.0.0.0',
    });
    const secret = makeItem({
      key: 'security.secret_key',
      type: 'string',
      secret: true,
      value: 'old',
    });

    const payload = buildSettingsUpdatePayload(
      [port, host, secret],
      {
        'server.port': { text: '9000', initialText: '8080', secret: false },
        'server.host': { text: '0.0.0.0', initialText: '0.0.0.0', secret: false },
        'security.secret_key': { text: '', initialText: '', secret: true },
      },
      new Set(['server.port'])
    );

    expect(payload.updates).toEqual([]);
    expect(payload.resetKeys).toEqual(['server.port']);
    expect(payload.fieldErrors).toEqual({});
  });

  it('detects abort and revision conflict errors', () => {
    expect(isAbortError({ code: 'ERR_CANCELED' })).toBe(true);
    expect(isAbortError(new DOMException('aborted', 'AbortError'))).toBe(true);
    expect(isRevisionConflictError({ code: 'settings_revision_conflict' })).toBe(true);
    expect(isRevisionConflictError({ status: 409 })).toBe(true);
    expect(isRevisionConflictError(new Error('other'))).toBe(false);
  });
});
