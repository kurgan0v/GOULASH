import type { ReactNode } from 'react';

import { safeUrl } from '@/shared/lib/format';

/** A link to another site. */
export function ExternalLink({ href, children }: { href: string; children: ReactNode }) {
  const url = safeUrl(href);
  if (!url) return <span>{children}</span>;
  return (
    <a href={url} target="_blank" rel="noopener noreferrer nofollow">
      {children}
    </a>
  );
}
