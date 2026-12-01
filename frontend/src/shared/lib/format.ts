import { ApiError } from '@/shared/api/client';
import { texts } from '@/shared/texts';

/** Formats +79161234567 as +7 916 123-45-67; anything else is shown as it is. */
export function formatPhone(phone: string): string {
  const m = /^\+7(\d{3})(\d{3})(\d{2})(\d{2})$/.exec(phone);
  return m ? `+7 ${m[1]} ${m[2]}-${m[3]}-${m[4]}` : phone;
}

/**
 * Returns the URL when it is a plain http or https link, and null otherwise. Every link the
 * interface renders goes through it, so a javascript: or data: address that slipped into a card
 * can never become a clickable link.
 */
export function safeUrl(raw: string): string | null {
  try {
    const u = new URL(raw);
    return u.protocol === 'https:' || u.protocol === 'http:' ? u.href : null;
  } catch {
    return null;
  }
}

/** The host of a URL without "www.", for showing a link compactly. */
export function hostOf(raw: string): string {
  try {
    return new URL(raw).hostname.replace(/^www\./, '');
  } catch {
    return raw;
  }
}

const dateFormat = new Intl.DateTimeFormat('ru-RU', {
  day: 'numeric',
  month: 'long',
  hour: '2-digit',
  minute: '2-digit',
});

export function formatDateTime(iso: string): string {
  return dateFormat.format(new Date(iso));
}

/** The text to show for a failed call. */
export function errorMessage(err: unknown): string {
  if (!(err instanceof ApiError)) return texts.errors.generic;
  switch (err.code) {
    case 'rate_limited':
      return texts.errors.rate_limited(err.retryAfter);
    case 'daily_budget_exhausted':
    case 'invalid_category':
    case 'invalid_region':
    case 'invalid_note':
    case 'not_found':
    case 'network':
      return texts.errors[err.code];
    default:
      return texts.errors.generic;
  }
}
