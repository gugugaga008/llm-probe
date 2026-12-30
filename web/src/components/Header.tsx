import React, { useEffect, useRef } from 'react';
import type { ThemeMode, ViewName } from '../types';
import { ModelLensLogo } from './Icons';

interface HeaderProps {
  onLogout?: () => void;
  view: ViewName;
  prevView: ViewName;
  recordsCount: number;
  channelsCount: number;
  railOpen: boolean;
  theme: ThemeMode;
  onToggleRail: () => void;
  onNavigate: (v: ViewName) => void;
  onCycleTheme: () => void;
  onOpenLogs: () => void;
  onOpenAddSupplier: () => void;
}

export function Header({
  onLogout,
  view,
  prevView,
  recordsCount,
  channelsCount,
  railOpen,
  theme,
  onToggleRail,
  onNavigate,
  onCycleTheme,
  onOpenLogs,
  onOpenAddSupplier,
}: HeaderProps) {
  const navRef = useRef<HTMLElement | null>(null);
  const sliderRef = useRef<HTMLDivElement | null>(null);
  const activeKey = view === 'report' ? (prevView === 'compare' ? 'compare' : 'history') : view;

  useEffect(() => {
    const update = () => {
      const nav = navRef.current;
      const slider = sliderRef.current;
      if (!nav || !slider) return;
      const active = nav.querySelector(`.nav-link[data-key="${activeKey}"]`) as HTMLElement | null;
      if (!active) return;
      const left = active.offsetLeft;
      const right = left + active.offsetWidth;
      slider.style.width = `${active.offsetWidth}px`;
      slider.style.transform = `translateX(${left}px)`;
      if (left < nav.scrollLeft) nav.scrollLeft = left;
      else if (right > nav.scrollLeft + nav.clientWidth) nav.scrollLeft = right - nav.clientWidth;
    };
    const frame = requestAnimationFrame(update);
    window.addEventListener('resize', update);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener('resize', update);
    };
  }, [activeKey, recordsCount, channelsCount]);

  const themeLabel = theme === 'dark' ? '暗房极黑' : theme === 'warm' ? '博物暖纸' : '画报纯白';

  return (
    <header className="site-header">
      <div className="header-inner">
        <div className="header-left">
          <button
            className={`btn-icon ${railOpen ? 'active' : ''}`}
            onClick={onToggleRail}
            data-tip="侧边历史栏"
            aria-label="切换侧边历史栏"
            aria-controls="side-rail"
            aria-expanded={railOpen}
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
              <rect x="3" y="3" width="18" height="18" rx="2" />
              <path d="M9 3v18" />
            </svg>
          </button>
          <div className="wordmark" onClick={() => onNavigate('home')} data-tip="返回首页">
            <ModelLensLogo size={22} />
            <span className="wordmark-en">ModelLens</span>
            <span className="wordmark-cn">镜测</span>
          </div>
        </div>

        <nav ref={navRef} className="top-nav" aria-label="主导航">
          <button
            className={`nav-link ${activeKey === 'home' ? 'active' : ''}`}
            data-key="home"
            onClick={() => onNavigate('home')}
            data-tip="快速发起单站检测 + 查看中转站实力排行"
          >
            首页
          </button>
          <button
            className={`nav-link ${activeKey === 'compare' ? 'active' : ''}`}
            data-key="compare"
            onClick={() => onNavigate('compare')}
            data-tip="独立的多中转站横向对比页"
          >
            对比
          </button>
          <button
            className={`nav-link ${activeKey === 'history' ? 'active' : ''}`}
            data-key="history"
            onClick={() => onNavigate('history')}
            data-tip="每次单站检测历史记录，点击进入完整报告"
          >
            记录 <span className="nav-count">{recordsCount}</span>
          </button>
          <button className={`nav-link ${activeKey === 'advanced' ? 'active' : ''}`} data-key="advanced" onClick={() => onNavigate('advanced')}>
            高级测试
          </button>
          <button className={`nav-link ${activeKey === 'principles' ? 'active' : ''}`} data-key="principles" onClick={() => onNavigate('principles')} data-tip="查看测试原理">
            原理
          </button>
          <button className={`nav-link ${activeKey === 'schedules' ? 'active' : ''}`} data-key="schedules" onClick={() => onNavigate('schedules')}>
            计划
          </button>
          <button
            className={`nav-link ${activeKey === 'channels' ? 'active' : ''}`}
            data-key="channels"
            onClick={() => onNavigate('channels')}
            data-tip="管理中转站接口、协议与 API 密钥"
          >
            供应商 <span className="nav-count">{channelsCount}</span>
          </button>
          <button
            className={`nav-link ${activeKey === 'settings' ? 'active' : ''}`}
            data-key="settings"
            onClick={() => onNavigate('settings')}
            data-tip="外观主题、数据目录隔离与指纹库同步"
          >
            偏好
          </button>
          <div ref={sliderRef} className="nav-slider" />
        </nav>

        <div className="header-right">
          {onLogout && <button className="btn-quiet header-logout" onClick={onLogout}>退出登录</button>}
          <button
            className="btn-icon"
            onClick={onOpenLogs}
            data-tip="查看本地运行日志与 HTTP 请求记录（密钥已脱敏）"
            aria-label="运行日志"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
              <polyline points="4 17 10 11 4 5" />
              <line x1="12" y1="19" x2="20" y2="19" />
            </svg>
          </button>
          <button
            className="btn-icon"
            onClick={onCycleTheme}
            data-tip={`快捷切换主题（当前：${themeLabel}）`}
            aria-label="切换主题"
          >
            {theme === 'dark' ? (
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
                <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
              </svg>
            ) : theme === 'warm' ? (
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
                <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" />
                <path d="M19 3v4M21 5h-4" />
              </svg>
            ) : (
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
                <circle cx="12" cy="12" r="4" />
                <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
              </svg>
            )}
          </button>
          <button
            className="btn-line header-add"
            aria-label="添加中转站"
            onClick={onOpenAddSupplier}
            data-tip="粘贴文本/Base64 或手动添加新的中转站"
          >
            + <span>添加中转站</span>
          </button>
        </div>
      </div>
    </header>
  );
}
