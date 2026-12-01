import {
  createRootRoute,
  createRoute,
  createRouter,
  type RouterHistory,
} from '@tanstack/react-router';

import { HomePage } from '@/pages/HomePage';
import { NotFoundPage } from '@/pages/NotFoundPage';
import { SearchPage } from '@/pages/SearchPage';
import { ShortlistPage } from '@/pages/ShortlistPage';

import { Layout } from './Layout';

const rootRoute = createRootRoute({ component: Layout, notFoundComponent: NotFoundPage });

const homeRoute = createRoute({ getParentRoute: () => rootRoute, path: '/', component: HomePage });

export const searchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/searches/$searchId',
  component: function SearchRoute() {
    const { searchId } = searchRoute.useParams();
    return <SearchPage key={searchId} searchId={searchId} />;
  },
});

const shortlistRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/shortlist',
  component: ShortlistPage,
});

const routeTree = rootRoute.addChildren([homeRoute, searchRoute, shortlistRoute]);

export function createAppRouter(history?: RouterHistory) {
  return createRouter({
    routeTree,
    defaultPreload: 'intent',
    defaultViewTransition: true,
    scrollRestoration: true,
    ...(history ? { history } : {}),
  });
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof createAppRouter>;
  }
}
