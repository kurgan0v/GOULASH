import { Link, Outlet } from '@tanstack/react-router';
import { Badge } from 'antd';

import { useShortlist } from '@/entities/queries';
import { texts } from '@/shared/texts';

export function Layout() {
  const shortlist = useShortlist();
  return (
    <div className="shell">
      <header className="header">
        <div className="header-inner">
          <Link to="/" className="brand">
            <svg className="brand-mark" viewBox="0 0 32 32" aria-hidden="true">
              <rect width="32" height="32" rx="8" fill="#22d3ee" />
              <path d="M9 9h7v7H9zM16 16h7v7h-7z" fill="#0b0f14" />
            </svg>
            <span>
              {texts.brand}
              <small>{texts.brandNote}</small>
            </span>
          </Link>
          <nav className="nav">
            <Link to="/" activeOptions={{ exact: true }} activeProps={{ className: 'active' }}>
              {texts.nav.search}
            </Link>
            <Link to="/shortlist" activeProps={{ className: 'active' }}>
              <Badge
                count={shortlist.data?.length ?? 0}
                size="small"
                offset={[8, -2]}
                color="#22d3ee"
                style={{ color: '#0b0f14' }}
              >
                <span style={{ color: 'inherit' }}>{texts.nav.shortlist}</span>
              </Badge>
            </Link>
          </nav>
        </div>
      </header>
      <main className="content">
        <Outlet />
      </main>
      <footer className="footer">
        <div className="footer-inner">{texts.footer}</div>
      </footer>
    </div>
  );
}
