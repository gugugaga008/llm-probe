import React, { useEffect, useState } from 'react';
import { api } from '../api/client';

type Action = 'enable' | 'disable' | 'regenerate';
type Notify = (message: string, type: 'ok' | 'warn') => void;

function downloadCodes(codes: string[]) {
  const link = document.createElement('a');
  link.download = 'ModelLens-recovery-codes.txt';
  link.href = URL.createObjectURL(new Blob([codes.join('\r\n') + '\r\n'], { type: 'text/plain' }));
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}

export function TotpSettings({ notify }: { notify: Notify }) {
  const [enabled, setEnabled] = useState<boolean>();
  const [remaining, setRemaining] = useState(0);
  const [action, setAction] = useState<Action>();
  const [setup, setSetup] = useState<{ secret: string; qr: string }>();
  const [codes, setCodes] = useState<string[]>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    void api.authStatus().then((status) => {
      setEnabled(status.totpEnabled);
      setRemaining(status.remainingRecoveryCodes ?? 0);
    }).catch(() => setError('无法读取双因素认证状态，请刷新页面重试。'));
  }, []);

  function cancel() {
    setAction(undefined);
    setSetup(undefined);
    setError('');
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      notify('已复制到剪贴板', 'ok');
    } catch {
      notify('无法访问剪贴板，请手动复制。', 'warn');
    }
  }

  async function startSetup() {
    setBusy(true);
    setError('');
    try {
      const { secret, otpauthUrl } = await api.setupTotp();
      const { default: QRCode } = await import('qrcode');
      const svg = await QRCode.toString(otpauthUrl, { type: 'svg', margin: 4, errorCorrectionLevel: 'M' });
      setSetup({ secret, qr: 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg) });
      setAction('enable');
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !action) return;
    const form = new FormData(event.currentTarget);
    const password = String(form.get('password') ?? '');
    const code = String(form.get('code'));
    setBusy(true);
    setError('');
    try {
      if (action === 'disable') {
        await api.disableTotp(password, code);
        setEnabled(false);
        setRemaining(0);
        notify('双因素认证已关闭', 'ok');
      } else {
        const result = action === 'enable' ? await api.enableTotp(code) : await api.regenerateCodes(password, code);
        setCodes(result.recoveryCodes);
        setEnabled(true);
        setRemaining(result.remainingRecoveryCodes);
      }
      cancel();
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="totp-card" aria-labelledby="totp-heading">
      <div className="totp-row">
        <h2 id="totp-heading">双因素认证（TOTP）</h2>
        {enabled !== undefined && <span className="totp-status">{enabled ? '已开启' : '未开启'}</span>}
      </div>
      {enabled !== undefined && <p>{enabled ? `剩余 ${remaining} / 8 个一次性恢复码` : '登录时，输入密码后还需验证手机上的动态码。'}</p>}
      {!action && !codes && enabled !== undefined && (
        <div className="totp-row">
          {enabled ? <>
            <button className="btn-line" onClick={() => setAction('regenerate')}>重新生成恢复码</button>
            <button className="btn-quiet" onClick={() => setAction('disable')}>关闭双因素认证</button>
          </> : <button className="btn-line" disabled={busy} onClick={startSetup}>{busy ? '准备中…' : '开启双因素认证'}</button>}
        </div>
      )}
      {action && <form className="totp-form" onSubmit={submit}>
        {setup && <div className="totp-row totp-setup">
          <img src={setup.qr} width="208" height="208" alt="验证器绑定二维码" />
          <div>
            <strong>用验证器 App 扫码</strong>
            <p>请在 10 分钟内完成绑定。无法扫码时，可手动输入密钥：</p>
            <code className="mono">{setup.secret}</code>
            <button type="button" className="btn-line" onClick={() => copy(setup.secret)}>复制密钥</button>
          </div>
        </div>}
        {action === 'regenerate' && <p>重新生成后，旧恢复码将全部失效。</p>}
        {action !== 'enable' && <label>当前密码
          <input className="input" name="password" type="password" autoComplete="current-password" required autoFocus />
        </label>}
        <label>{action === 'disable' ? '6 位动态码或一次性恢复码' : '6 位动态码'}
          <input className="input auth-code" name="code" required autoFocus={action === 'enable'} autoComplete="one-time-code"
            inputMode={action === 'disable' ? 'text' : 'numeric'} maxLength={action === 'disable' ? 16 : 6}
            pattern={action === 'disable' ? undefined : '[0-9]{6}'} />
        </label>
        <div className="totp-row">
          <button className="btn-cta" disabled={busy}>{action === 'enable' ? '确认开启' : action === 'disable' ? '确认关闭' : '确认重新生成'}</button>
          <button type="button" className="btn-quiet" disabled={busy} onClick={cancel}>取消</button>
        </div>
      </form>}
      {error && <div role="alert">{error}</div>}
      {codes && <div className="totp-codes">
        <strong>恢复码仅显示一次，请妥善保存</strong>
        <p>无法使用验证器时，每个恢复码可替代一次动态码。</p>
        <div className="totp-grid mono">{codes.map((code) => <span key={code}>{code}</span>)}</div>
        <div className="totp-row">
          <button className="btn-line" onClick={() => copy(codes.join('\n'))}>一键复制全部</button>
          <button className="btn-line" onClick={() => downloadCodes(codes)}>下载 .txt</button>
          <button className="btn-cta" onClick={() => setCodes(undefined)}>我已保存</button>
        </div>
      </div>}
      {enabled && <details>
        <summary>手机和恢复码都丢失了？</summary>
        通过 SSH 删除数据目录下的 <code>.totp.json</code> 后重启服务，或设置 <code>MODELLENS_TOTP_RESET=1</code> 重启一次。重置后请移除该变量并重新绑定。
      </details>}
    </section>
  );
}
