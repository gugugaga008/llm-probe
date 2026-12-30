import React, { useEffect, useState } from 'react';
import { api, type AuthStatus } from '../api/client';
import { App } from '../App';
import { ModelLensLogo } from './Icons';

export function AuthGate() {
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [challenge, setChallenge] = useState('');
  const [recovery, setRecovery] = useState(false);
  const [lowCodes, setLowCodes] = useState(false);

  function resetStep() {
    setChallenge('');
    setRecovery(false);
    setError('');
  }

  function signedOut() {
    setAuth({ enabled: true, authenticated: false });
    resetStep();
    setLowCodes(false);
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
      if (challenge) {
        const result = await api.verifyTotp(challenge, String(form.get('code')), recovery);
        setLowCodes(result.usedRecoveryCode && result.remainingRecoveryCodes <= 2);
      } else {
        const result = await api.login(String(form.get('username')), String(form.get('password')), form.has('rememberDevice'));
        if (result.requiresTotp && result.challengeToken) {
          setChallenge(result.challengeToken);
          return;
        }
      }
      const status = await api.authStatus();
      if (!status.authenticated) throw new Error('无法保存登录状态，请允许浏览器使用 Cookie。');
      resetStep();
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

  if (auth?.authenticated) return <App onLogout={auth.enabled ? logout : undefined} lowCodes={lowCodes} />;
  if (!auth && !error) return null;
  return (
    <main className="login-page">
      <form className="login-form" onSubmit={login}>
        <div className="login-brand"><ModelLensLogo size={26} />ModelLens <span>镜测</span></div>
        {auth && !challenge && <>
          <label>用户名<input name="username" className="input" autoComplete="username" required autoFocus /></label>
          <label>密码<input name="password" className="input" type="password" autoComplete="current-password" required /></label>
          <label className="login-remember"><input type="checkbox" name="rememberDevice" />记住此设备（30 天）</label>
        </>}
        {challenge && <label className="view-fade" key={recovery ? 'recovery' : 'totp'}>
          {recovery ? '请输入 8 位一次性恢复码' : '请输入验证器 App 中的 6 位动态码'}
          <input name="code" className="input auth-code" autoComplete="one-time-code" required autoFocus
            inputMode={recovery ? 'text' : 'numeric'} maxLength={recovery ? 16 : 6} pattern={recovery ? undefined : '[0-9]{6}'}
            placeholder={recovery ? 'XXXX-XXXX' : '000000'} />
        </label>}
        {error && <div role="alert">{error}</div>}
        {auth ? <button className="btn-cta lg" disabled={busy}>{busy ? '登录中…' : challenge ? '验证并登录' : '登录'}</button>
          : <button className="btn-line" type="button" onClick={() => window.location.reload()}>重新连接</button>}
        {challenge && <div className="login-links">
          <button type="button" className="btn-quiet" disabled={busy} onClick={() => { setRecovery(!recovery); setError(''); }}>
            {recovery ? '改用动态码' : '使用一次性恢复码'}
          </button>
          <button type="button" className="btn-quiet" disabled={busy} onClick={resetStep}>返回上一步</button>
        </div>}
      </form>
    </main>
  );
}
