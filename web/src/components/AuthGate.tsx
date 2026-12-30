import React, { useEffect, useState } from 'react';
import { api, type AuthStatus } from '../api/client';
import { App } from '../App';
import { ModelLensLogo } from './Icons';

export function AuthGate() {
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  function signedOut() {
    setAuth({ enabled: true, authenticated: false });
    setError('');
  }

  useEffect(() => {
    let active = true;
    window.addEventListener('modellens:unauthorized', signedOut);
    void api.authStatus().then((status) => {
      if (active) setAuth(status);
    }).catch(() => {
      if (active) setError('无法连接到服务，请检查网络后重试。');
    });
    return () => {
      active = false;
      window.removeEventListener('modellens:unauthorized', signedOut);
    };
  }, []);

  async function login(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const form = new FormData(event.currentTarget);
    setError('');
    setBusy(true);
    try {
      await api.login(String(form.get('username')), String(form.get('password')));
      const status = await api.authStatus();
      if (!status.authenticated) throw new Error('无法保存登录状态，请允许浏览器使用 Cookie。');
      setAuth(status);
    } catch (err) {
      setError(err instanceof TypeError ? '无法连接到服务，请稍后重试。' : (err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function logout() {
    await api.logout();
    signedOut();
  }

  if (auth?.authenticated) return <App onLogout={auth.enabled ? logout : undefined} />;
  if (!auth && !error) return null;
  return (
    <main className="login-page">
      <form className="login-form" onSubmit={login}>
        <div className="login-brand"><ModelLensLogo size={26} />ModelLens <span>镜测</span></div>
        {auth && <>
          <label>用户名<input name="username" className="input" autoComplete="username" required autoFocus /></label>
          <label>密码<input name="password" className="input" type="password" autoComplete="current-password" required /></label>
        </>}
        {error && <div role="alert">{error}</div>}
        {auth ? <button className="btn-cta lg" disabled={busy}>{busy ? '登录中…' : '登录'}</button>
          : <button className="btn-line" type="button" onClick={() => window.location.reload()}>重新连接</button>}
      </form>
    </main>
  );
}
