import type { Router } from 'vue-router';
import { resolveLoginRedirect } from '@/utils/login-redirect';

export interface UnauthorizedHandlers {
  getToken: () => string | null;
  clearSession: () => void;
}

let registeredRouter: Router | null = null;
let registeredHandlers: UnauthorizedHandlers | null = null;

export function registerUnauthorizedRouter(router: Router | null): void {
  registeredRouter = router;
}

export function registerUnauthorizedHandlers(handlers: UnauthorizedHandlers | null): void {
  registeredHandlers = handlers;
}

/**
 * 处理 401 未授权响应
 * 仅当前请求使用的 token 仍为当前会话时，清除登录状态并跳转。
 */
export function handleUnauthorized(requestToken: string | null): boolean {
  const handlers = registeredHandlers;
  if (!requestToken || !handlers || handlers.getToken() !== requestToken) {
    return false;
  }
  handlers.clearSession();

  const router = registeredRouter;
  if (!router) {
    return true;
  }

  const currentRoute = router.currentRoute.value;
  const redirect = resolveLoginRedirect(router, currentRoute.fullPath);
  const query = redirect === '/' ? {} : { redirect };

  if (currentRoute.name === 'Login') {
    if (currentRoute.query.redirect !== query.redirect) {
      void router.replace({ name: 'Login', query });
    }
    return true;
  }

  void router.replace({
    name: 'Login',
    query,
  });
  return true;
}
