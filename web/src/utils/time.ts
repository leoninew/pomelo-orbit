import dayjs, { extend, locale as setDayjsLocale, type Dayjs } from 'dayjs';
import 'dayjs/locale/zh-cn';
import relativeTime from 'dayjs/plugin/relativeTime';
import timezone from 'dayjs/plugin/timezone';
import utc from 'dayjs/plugin/utc';
import i18n, { getLocale, onLocaleChange, type Locale } from '@/i18n';

extend(utc);
extend(timezone);
extend(relativeTime);

function syncDayjsLocale(locale: Locale) {
  setDayjsLocale(locale === 'zh-CN' ? 'zh-cn' : 'en');
}

syncDayjsLocale(getLocale());
onLocaleChange(syncDayjsLocale);

export function formatTime(time?: string | null, format = 'YYYY-MM-DD HH:mm:ss'): string {
  if (!time) {
    return '-';
  }
  const parsed = dayjs.utc(time);
  if (!parsed.isValid()) {
    return '-';
  }
  return parsed.local().format(format);
}

export function formatRelativeTime(time?: string | null): string {
  if (!time) {
    return '-';
  }
  const parsed = dayjs.utc(time);
  if (!parsed.isValid()) {
    return '-';
  }
  return parsed.local().fromNow();
}

export function nowUTC(): string {
  return dayjs().utc().toISOString();
}

export function nowUnixTimestamp(): number {
  return Math.floor(Date.now() / 1000);
}

export function getTodayStart(): Dayjs {
  return dayjs().startOf('day');
}

export function delayAsync(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal?.aborted) {
      resolve();
      return;
    }
    const timer = setTimeout(finish, ms);
    signal?.addEventListener('abort', finish, { once: true });

    function finish() {
      clearTimeout(timer);
      signal?.removeEventListener('abort', finish);
      resolve();
    }
  });
}

export function formatDuration(startTime?: string | null, endTime?: string | null): string {
  if (!startTime || !endTime) {
    return '';
  }

  const start = dayjs.utc(startTime);
  const end = dayjs.utc(endTime);
  if (!start.isValid() || !end.isValid()) {
    return '';
  }

  const diffMs = end.diff(start);
  if (!Number.isFinite(diffMs) || diffMs < 0) {
    return '';
  }

  const seconds = Math.floor(diffMs / 1000);
  const minutes = Math.floor(seconds / 60);
  const hours = Math.floor(minutes / 60);
  const days = Math.floor(hours / 24);
  const t = i18n.global.t;

  if (days > 0) {
    const remainHours = hours % 24;
    return remainHours > 0
      ? t('common.durationDaysHours', { days, hours: remainHours })
      : t('common.durationDays', { days });
  }

  if (hours > 0) {
    const remainMinutes = minutes % 60;
    return remainMinutes > 0
      ? t('common.durationHoursMinutes', { hours, minutes: remainMinutes })
      : t('common.durationHours', { hours });
  }

  if (minutes > 0) {
    const remainSeconds = seconds % 60;
    return remainSeconds > 0
      ? t('common.durationMinutesSeconds', { minutes, seconds: remainSeconds })
      : t('common.durationMinutes', { minutes });
  }

  return t('common.durationSeconds', { seconds });
}
