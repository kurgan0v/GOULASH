import type { ReactNode } from 'react';

import { safeUrl } from '@/shared/lib/format';

/**
 * A link to another site. Addresses come from web pages, so only http and https become links;
 * anything else is shown as text. The other site gets no access to this page and no referrer.
 */
export function ExternalLink({ href, children }: { href: string; children: ReactNode }) {
  const url = safeUrl(href);
  if (!url) return <span>{children}</span>;
  return (
    <a href={url} target="_blank" rel="noopener noreferrer nofollow">
      {children}
    </a>
  );
}
