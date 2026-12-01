import { Link, Outlet } from '@tanstack/react-router';

import { useShortlist } from '@/entities/shortlist';
import { texts } from '@/shared/texts';

export function Layout() {
  const shortlist = useShortlist();
  return (
    <div className="shell">
      <header className="header">
        <div className="header-inner">
          <Link to="/" className="brand">
            <svg className="brand-mark" viewBox="0 0 32 32" aria-hidden="true">
              <rect width="32" height="32" rx="8" fill="#e3ede8" />
              <path d="M9 9h7v7H9zM16 16h7v7h-7z" fill="#2f5d50" />
            </svg>
            <span className="brand-text">
              {texts.brand}
              <small>{texts.brandNote}</small>
            </span>
          </Link>
          <nav className="nav">
            <Link to="/" activeOptions={{ exact: true }} activeProps={{ className: 'active' }}>
              {texts.nav.search}
            </Link>
            <Link to="/shortlist" activeProps={{ className: 'active' }}>
              {texts.nav.shortlist}
              {(shortlist.data?.length ?? 0) > 0 && (
                <span className="nav-count">{shortlist.data?.length}</span>
              )}
            </Link>
          </nav>
        </div>
      </header>
      <main className="content">
        <Outlet />
      </main>
    </div>
  );
}
