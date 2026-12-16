import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  ChevronRight,
  Download,
  LogOut,
  Palette,
  RefreshCw,
  SlidersHorizontal,
  UserCheck,
  Wrench,
} from 'lucide-react';
import { api, type QRStartInfo, type UpdateInfo } from '../api';
import { Badge, Button, QRMatrixSVG } from '../components';
import { useTheme } from '../theme/ThemeProvider';
import { useSession, type NavTab } from './SessionContext';

const APP_VERSION = 'v0.1.0';

interface StepItem {
  id: NavTab;
  code: string;
  label: string;
}

const WORKFLOW_STEPS: StepItem[] = [
  { id: 'stages', code: '01 // STAGE', label: '关卡目录' },
  { id: 'squad', code: '02 // SQUAD', label: '编队配置' },
  { id: 'solver', code: '03 // SOLVE', label: '战术推演' },
  { id: 'result', code: '04 // EXPORT', label: '战报与导出' },
];

function formatAccountDisplay(
  nick: string | undefined,
  gameUid: string | undefined,
  uid: string | undefined
): string {
  const cleanNick = (nick ?? '').trim();
  const cleanGameUid = (gameUid ?? '').trim();
  const cleanUid = (uid ?? '').trim();

  if (cleanNick) {
    if (cleanNick.includes('#')) return cleanNick;
    const suffix = cleanGameUid.length >= 4 ? cleanGameUid.slice(-4) : cleanUid.slice(-4);
    return suffix ? `${cleanNick}#${suffix}` : cleanNick;
  }
  if (cleanGameUid) return `ID#${cleanGameUid.slice(-4)}`;
  if (cleanUid) return `ID#${cleanUid.slice(-4)}`;
  return '已登录';
}

/**
 * 顶部 4 步战术工作台外壳（插槽化设计，与业务完全解耦）。
 */
export const AppShell: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const {
    activeTab,
    setActiveTab,
    checks,
    refreshPreflight,
    ping,
    accounts,
    refreshAccount,
    roster,
    syncingRoster,
    syncRoster,
  } = useSession();
  const { activeTheme, themes, setTheme, density, setDensity } = useTheme();

  // ENV 悬停更新浮层状态
  const [envOpen, setEnvOpen] = useState(false);
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [downloadingUpdate, setDownloadingUpdate] = useState(false);
  const [updatingStatus, setUpdatingStatus] = useState<string | null>(null);
  const [downloadProgress, setDownloadProgress] = useState<number>(0);
  const [downloadMeta, setDownloadMeta] = useState<string>('');
  const [rebuildProgress, setRebuildProgress] = useState<number>(0);
  const [rebuildMeta, setRebuildMeta] = useState<string>('');
  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(null);
  const [updateErr, setUpdateErr] = useState<string | null>(null);
  const autoCheckedRef = useRef(false);
  const rebuildDoneStepsRef = useRef<Set<string>>(new Set());

  // 账号悬停浮层状态（已登录展示切换/退出，未登录弹出森空岛二维码）
  const [accOpen, setAccOpen] = useState(false);
  const [qr, setQR] = useState<QRStartInfo | null>(null);
  const [qrStatus, setQRStatus] = useState('');
  const [qrLoading, setQRLoading] = useState(false);
  const pollTimer = useRef<number | null>(null);

  // 主题面板状态
  const [themeOpen, setThemeOpen] = useState(false);

  const stopQRPolling = useCallback(() => {
    if (pollTimer.current !== null) {
      window.clearInterval(pollTimer.current);
      pollTimer.current = null;
    }
  }, []);

  const startHoverQR = useCallback(async () => {
    stopQRPolling();
    setQRLoading(true);
    setQRStatus('正在获取森空岛登录二维码...');
    try {
      const info = await api.account.startQRLogin();
      setQR(info);
      setQRStatus(info.text || '请使用森空岛 / 鹰角网络 App 扫码');
      pollTimer.current = window.setInterval(async () => {
        try {
          const res = await api.account.pollQRLogin();
          setQRStatus(res.text || `状态：${res.phase}`);
          if (res.phase === 'done') {
            stopQRPolling();
            setQR(null);
            await refreshAccount();
          } else if (res.phase === 'expired' || res.phase === 'error') {
            stopQRPolling();
          }
        } catch {
          stopQRPolling();
        }
      }, 2200);
    } catch (e) {
      setQRStatus(String(e));
    } finally {
      setQRLoading(false);
    }
  }, [refreshAccount, stopQRPolling]);

  useEffect(() => {
    return () => {
      stopQRPolling();
    };
  }, [stopQRPolling]);

  const isLoggedIn = ping?.cred_state === 'cred' || Boolean(accounts?.current);
  const currentRow =
    accounts?.accounts?.find((r) => r.current) ??
    accounts?.accounts?.find((r) => r.uid === accounts?.current);
  const accountLabel = isLoggedIn
    ? formatAccountDisplay(currentRow?.nick, currentRow?.game_uid || accounts?.game_uid, currentRow?.uid || ping?.uid)
    : '账号未登录';

  const hasFatal = checks.some((c) => !c.ok && c.fatal);
  const hasIssue = checks.some((c) => !c.ok);
  const envDotClass = hasFatal
    ? 'bg-status-danger'
    : hasIssue
    ? 'bg-status-warn'
    : 'bg-status-ok';
  const envText = hasFatal ? 'ENV ERR' : hasIssue ? 'ENV WARN' : 'ENV OK';

  // 监听 bootstrap 结构化进度与日志流，分别驱动「1. 下载游戏数据」与「2. 重建本地库」双进度条
  useEffect(() => {
    if (!downloadingUpdate) return;
    const REBUILD_KEYS = ['akdb.sqlite', 'stage 表', 'ranges.json'];
    const formatSize = (b: number) => `${(b / 1048576).toFixed(1)} MB`;
    const formatSpeed = (bps: number) =>
      bps >= 1048576 ? `${(bps / 1048576).toFixed(1)} MB/s` : `${Math.max(1, Math.round(bps / 1024))} KB/s`;

    const unsub = api.bootstrap.onLog((ev) => {
      if (ev.stream === 'progress') {
        const key = ev.stage_key ?? '';
        if (ev.phase === 'download') {
          if (ev.state === 'tick' && ev.total && ev.total > 0) {
            const done = ev.done ?? 0;
            const rawPct = Math.max(0, Math.min(100, (done / ev.total) * 100));
            // gamedata 源表占 0~85%，关卡文件占 85~100%
            const mapped = key === '关卡文件' ? 85 + rawPct * 0.15 : rawPct * 0.85;
            setDownloadProgress((prev) => Math.max(prev, Math.min(100, mapped)));
            const parts = [`${key} ${done}/${ev.total}`];
            if (ev.bytes && ev.bytes > 0) parts.push(formatSize(ev.bytes));
            if (ev.speed_bps && ev.speed_bps > 0) parts.push(formatSpeed(ev.speed_bps));
            setDownloadMeta(parts.join(' · '));
          } else if (ev.state === 'run') {
            setDownloadMeta(`正在拉取 ${key}...`);
          } else if (ev.state === 'ok' || ev.state === 'skip') {
            if (key === 'gamedata 源表') {
              setDownloadProgress((prev) => Math.max(prev, 85));
              setDownloadMeta('核心源表已就位');
            } else if (key === '关卡文件') {
              setDownloadProgress(100);
              setDownloadMeta('下载完成');
            }
          }
          return;
        }
        if (ev.phase === 'rebuild') {
          setDownloadProgress(100);
          setDownloadMeta((prev) => prev || '下载完成');
          if (ev.state === 'run') {
            setUpdatingStatus(`正在重建本地库：${key}...`);
            setRebuildMeta(`正在处理 ${key}...`);
            const doneCount = rebuildDoneStepsRef.current.size;
            const basePct = (doneCount / REBUILD_KEYS.length) * 100;
            setRebuildProgress((prev) => Math.max(prev, Math.min(95, basePct + 8)));
          } else if (ev.state === 'ok' || ev.state === 'skip') {
            if (REBUILD_KEYS.includes(key)) {
              rebuildDoneStepsRef.current.add(key);
            }
            const doneCount = rebuildDoneStepsRef.current.size;
            const pct = Math.min(96, (doneCount / REBUILD_KEYS.length) * 96);
            setRebuildProgress((prev) => Math.max(prev, pct));
            setRebuildMeta(`${key} 已完成 (${doneCount}/${REBUILD_KEYS.length})`);
          }
          return;
        }
      }

      // 回退解析 datapack 下载输出（如百分比）
      const line = (ev.line ?? '').trim();
      if (!line) return;
      if (ev.step === 'datapack') {
        const pctMatch = line.match(/(\d+(?:\.\d+)?)\s*%/);
        if (pctMatch) {
          const p = Math.max(0, Math.min(100, parseFloat(pctMatch[1])));
          setDownloadProgress((prev) => Math.max(prev, p));
        }
        setDownloadMeta(line);
      }
    });
    return unsub;
  }, [downloadingUpdate]);

  const runUpdateFlow = useCallback(
    async (info: UpdateInfo) => {
      const actions = info.actions ?? [];
      const needData = Boolean(info.data_update || actions.includes('rebuild'));
      const needPack = Boolean(info.pack_update || actions.includes('pack'));
      if (!info.checked || (!needData && !needPack)) return;

      setEnvOpen(true);
      setDownloadingUpdate(true);
      setUpdateErr(null);
      rebuildDoneStepsRef.current = new Set();
      setDownloadProgress(2);
      setDownloadMeta('准备连接数据源...');
      setRebuildProgress(0);
      setRebuildMeta('等待下载完成');
      try {
        if (needData) {
          setUpdatingStatus('发现游戏数据更新，正在下载并重建本地库...');
          await api.bootstrap.runRebuildData();
          setDownloadProgress(100);
          setDownloadMeta('下载完成');
        }
        if (needPack) {
          setUpdatingStatus('发现数据包更新，正在下载最新数据包...');
          setDownloadMeta('正在拉取离线数据包...');
          await api.bootstrap.fetchLatestDatapack();
          setDownloadProgress(100);
          setDownloadMeta('数据包下载完成');
        }
        setRebuildProgress(98);
        setRebuildMeta('正在刷新本地环境状态...');
        setUpdatingStatus('正在刷新本地环境状态...');
        await refreshPreflight();
        const refreshed = await api.bootstrap.checkUpdates().catch(() => info);
        setUpdateInfo(refreshed);
        setDownloadProgress(100);
        setRebuildProgress(100);
        setRebuildMeta('本地库重建完成');
        setUpdatingStatus('资源更新已完成');
      } catch (e) {
        setUpdateErr(String(e));
        setUpdatingStatus(null);
      } finally {
        setDownloadingUpdate(false);
      }
    },
    [refreshPreflight]
  );

  // 启动时静默检查一次更新：若检测到更新则自动弹出浮窗并开始下载
  useEffect(() => {
    if (autoCheckedRef.current) return;
    autoCheckedRef.current = true;
    let cancelled = false;
    (async () => {
      try {
        const info = await api.bootstrap.checkUpdates();
        if (cancelled) return;
        setUpdateInfo(info);
        const actions = info.actions ?? [];
        if (info.checked && (info.data_update || info.pack_update || actions.length > 0)) {
          await runUpdateFlow(info);
        }
      } catch {
        // 启动静默检查失败时不打扰用户
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [runUpdateFlow]);

  const handleManualCheckUpdate = async () => {
    if (checkingUpdate || downloadingUpdate) return;
    setCheckingUpdate(true);
    setUpdatingStatus(null);
    setUpdateErr(null);
    try {
      const info = await api.bootstrap.checkUpdates();
      setUpdateInfo(info);
      const actions = info.actions ?? [];
      if (info.checked && (info.data_update || info.pack_update || actions.length > 0)) {
        await runUpdateFlow(info);
      }
    } catch (e) {
      setUpdateErr(String(e));
      setUpdatingStatus(null);
    } finally {
      setCheckingUpdate(false);
    }
  };

  const handleAccountEnter = () => {
    setAccOpen(true);
    if (!isLoggedIn && !qr && !qrLoading) {
      void startHoverQR();
    }
  };

  const handleAccountLeave = () => {
    setAccOpen(false);
    if (!isLoggedIn && qr) {
      stopQRPolling();
      setQR(null);
      setQRStatus('');
      void api.account.cancelQRLogin().catch(() => {});
    }
  };

  const handleSwitchAccount = async (uid: string) => {
    try {
      await api.account.activate(uid);
      await refreshAccount();
      await syncRoster();
    } catch {
      // ignore
    }
  };

  const handleLogout = async () => {
    try {
      await api.account.logout();
      await refreshAccount();
    } catch {
      // ignore
    }
  };

  return (
    <div className="h-full flex flex-col bg-surface-canvas rios-grid-bg text-ink-primary relative overflow-hidden">
      {/* 极淡背景装饰水印 */}
      <div className="pointer-events-none select-none fixed right-6 top-14 text-right opacity-[0.028] leading-none z-0">
        <div className="font-display font-extrabold text-[72px] tracking-[0.14em] text-ink-primary">
          TACTICAL
        </div>
        <div className="font-display font-extrabold text-[48px] tracking-[0.18em] text-accent-primary">
          WORKBENCH
        </div>
      </div>

      {/* 顶部极简战术顶栏 (56px) */}
      <header className="h-14 shrink-0 bg-surface-panel border-b border-line-subtle px-5 flex items-center justify-between gap-4 relative z-30">
        {/* 左上：原创几何六边形线框标识 + 品牌 */}
        <div className="flex items-center gap-4 shrink-0">
          <button
            type="button"
            onClick={() => setActiveTab('stages')}
            className="flex items-center gap-2.5 text-left group"
          >
            <svg viewBox="0 0 28 28" className="w-7 h-7 shrink-0">
              <polygon
                points="14,1 26,8 26,20 14,27 2,20 2,8"
                fill="none"
                stroke="var(--rios-accent-primary)"
                strokeWidth="1.5"
              />
              <polygon
                points="14,6 21,10 21,18 14,22 7,18 7,10"
                fill="var(--rios-accent-soft)"
                stroke="var(--rios-accent-primary)"
                strokeWidth="1"
              />
              <line
                x1="14"
                y1="1"
                x2="14"
                y2="27"
                stroke="var(--rios-accent-primary)"
                strokeOpacity="0.45"
                strokeWidth="1"
              />
            </svg>
            <div>
              <div className="font-display font-bold text-sm tracking-[0.18em] text-ink-primary leading-none">
                R.I.O.S.
              </div>
              <div className="font-mono text-[9.5px] tracking-[0.12em] text-ink-muted mt-1 leading-none">
                TACTICAL SIMULATOR
              </div>
            </div>
          </button>

          <div className="h-6 w-px bg-line-subtle hidden sm:block" />
        </div>

        {/* 中间：4 步连贯推演工作台流 */}
        <nav className="flex items-center gap-1 min-w-0 overflow-x-auto">
          {WORKFLOW_STEPS.map((step, idx) => {
            const active = activeTab === step.id;
            return (
              <React.Fragment key={step.id}>
                <button
                  type="button"
                  onClick={() => setActiveTab(step.id)}
                  className={`relative px-3.5 py-1.5 rounded-control text-left transition-colors shrink-0 ${
                    active
                      ? 'bg-accent-soft text-ink-primary'
                      : 'text-ink-secondary hover:bg-surface-elevated hover:text-ink-primary'
                  }`}
                >
                  <div
                    className={`font-mono text-[10px] leading-tight ${
                      active ? 'text-accent-primary font-bold' : 'text-ink-muted'
                    }`}
                  >
                    {step.code}
                  </div>
                  <div className="text-[13px] font-semibold leading-tight mt-0.5">{step.label}</div>
                  {active && (
                    <span className="absolute left-0 right-0 -bottom-[7px] h-[2.5px] bg-accent-primary" />
                  )}
                </button>
                {idx < WORKFLOW_STEPS.length - 1 && (
                  <ChevronRight className="w-3.5 h-3.5 text-line-strong shrink-0" />
                )}
              </React.Fragment>
            );
          })}
        </nav>

        {/* 右上：ENV 悬停更新胶囊 + 账号悬停胶囊 + 主题/维护按钮 */}
        <div className="flex items-center gap-2 shrink-0">
          {/* ENV 状态胶囊（悬停弹出手动检查资源更新小面板；有更新自动弹出，下载期间锁定不关闭） */}
          <div
            className="relative"
            onMouseEnter={() => setEnvOpen(true)}
            onMouseLeave={() => {
              if (!downloadingUpdate) {
                setEnvOpen(false);
              }
            }}
          >
            <button
              type="button"
              onClick={() => setActiveTab('bootstrap')}
              className="h-8 px-3 rounded-full bg-surface-elevated border border-line-subtle hover:border-line-strong flex items-center gap-2 text-xs transition-colors"
            >
              <span className={`w-2 h-2 rounded-full ${envDotClass}`} />
              <span className="font-mono text-[11px] text-ink-primary">{envText}</span>
            </button>

            {envOpen && (
              <div className="absolute right-0 top-full pt-2 w-72 z-50">
                <div className="bg-surface-panel border border-line-strong rounded-panel shadow-elevated p-3 space-y-2.5">
                  <div className="flex items-center justify-between">
                    <span className="font-mono text-[10px] tracking-[0.16em] text-accent-primary">
                      RESOURCE &amp; ENV
                    </span>
                    <Badge tone={hasFatal ? 'danger' : hasIssue ? 'warn' : 'ok'}>
                      {checks.filter((c) => c.ok).length}/{checks.length || 6} 就绪
                    </Badge>
                  </div>

                  {updateInfo && (
                    <div className="text-xs bg-surface-inset border border-line-subtle rounded-control p-2 space-y-1">
                      <div className="flex items-center justify-between">
                        <span className="text-ink-secondary">资源更新状态</span>
                        <Badge tone={updateInfo.data_update || updateInfo.pack_update ? 'warn' : 'ok'}>
                          {updateInfo.data_update || updateInfo.pack_update ? '有更新' : '已是最新'}
                        </Badge>
                      </div>
                      <div className="font-mono text-[10px] text-ink-muted">
                        数据：{updateInfo.data_local || '-'} / {updateInfo.data_remote || '-'}
                      </div>
                    </div>
                  )}

                  {updatingStatus && (
                    <div className="text-[11px] text-accent-primary bg-accent-soft rounded-control p-2.5 space-y-2">
                      <div className="leading-snug font-medium">{updatingStatus}</div>

                      {/* 进度条 1：下载游戏数据 */}
                      <div className="space-y-1">
                        <div className="flex items-center justify-between gap-2 text-[10px]">
                          <span className="text-ink-primary">1. 下载游戏数据</span>
                          <span className="font-mono font-bold text-accent-primary shrink-0">
                            {Math.round(downloadProgress)}%
                          </span>
                        </div>
                        <div className="w-full h-1.5 rounded-full bg-surface-inset overflow-hidden">
                          <div
                            className="h-full bg-accent-primary transition-all duration-300"
                            style={{ width: `${Math.max(0, Math.min(100, downloadProgress))}%` }}
                          />
                        </div>
                        {downloadMeta && (
                          <div
                            className="font-mono text-[10px] text-ink-muted truncate"
                            title={downloadMeta}
                          >
                            {downloadMeta}
                          </div>
                        )}
                      </div>

                      {/* 进度条 2：重建本地库 */}
                      <div className="space-y-1 pt-0.5 border-t border-line-subtle/60">
                        <div className="flex items-center justify-between gap-2 text-[10px]">
                          <span className="text-ink-primary">2. 重建本地库</span>
                          <span className="font-mono font-bold text-accent-primary shrink-0">
                            {Math.round(rebuildProgress)}%
                          </span>
                        </div>
                        <div className="w-full h-1.5 rounded-full bg-surface-inset overflow-hidden">
                          <div
                            className="h-full bg-status-ok transition-all duration-300"
                            style={{ width: `${Math.max(0, Math.min(100, rebuildProgress))}%` }}
                          />
                        </div>
                        {rebuildMeta && (
                          <div
                            className="font-mono text-[10px] text-ink-muted truncate"
                            title={rebuildMeta}
                          >
                            {rebuildMeta}
                          </div>
                        )}
                      </div>
                    </div>
                  )}

                  {updateErr && (
                    <div className="text-[11px] text-status-danger bg-status-danger-soft rounded-control p-2">
                      {updateErr}
                    </div>
                  )}

                  <div className="flex flex-col gap-1.5">
                    <Button
                      size="sm"
                      variant="primary"
                      onClick={handleManualCheckUpdate}
                      disabled={checkingUpdate || downloadingUpdate}
                      className="w-full"
                    >
                      <RefreshCw
                        className={`w-3.5 h-3.5 ${checkingUpdate || downloadingUpdate ? 'animate-spin' : ''}`}
                      />
                      {downloadingUpdate
                        ? downloadProgress < 100
                          ? `正在下载数据 (${Math.round(downloadProgress)}%)...`
                          : `正在重建本地库 (${Math.round(rebuildProgress)}%)...`
                        : checkingUpdate
                        ? '正在检查资源更新...'
                        : '手动检查资源更新'}
                    </Button>
                    <div className="grid grid-cols-2 gap-1.5">
                      <Button
                        size="sm"
                        disabled={downloadingUpdate}
                        onClick={() => void refreshPreflight()}
                      >
                        重新自检
                      </Button>
                      <Button
                        size="sm"
                        onClick={() => {
                          if (!downloadingUpdate) setEnvOpen(false);
                          setActiveTab('bootstrap');
                        }}
                      >
                        <Wrench className="w-3 h-3" />
                        维护面板
                      </Button>
                    </div>
                  </div>
                </div>
              </div>
            )}
          </div>

          {/* 账号胶囊（无前置圆点！未登录悬停弹二维码，已登录悬停弹玩家ID/切换/退出） */}
          <div
            className="relative"
            onMouseEnter={handleAccountEnter}
            onMouseLeave={handleAccountLeave}
          >
            <button
              type="button"
              onClick={() => setActiveTab('account')}
              className="h-8 px-3.5 rounded-full bg-surface-elevated border border-line-subtle hover:border-accent-primary/60 flex items-center gap-2.5 text-xs transition-colors"
            >
              <span className="font-mono font-semibold text-ink-primary">{accountLabel}</span>
              {isLoggedIn && (
                <>
                  <span className="h-3.5 w-px bg-line-strong" />
                  <span className="text-ink-secondary">
                    干员数量：
                    <span className="font-mono font-semibold text-accent-primary">
                      {roster ? `${roster.count}人` : '--'}
                    </span>
                  </span>
                </>
              )}
            </button>

            {accOpen && (
              <div className="absolute right-0 top-full pt-2 w-72 z-50">
                <div className="bg-surface-panel border border-line-strong rounded-panel shadow-elevated p-3 space-y-3">
                  {!isLoggedIn ? (
                    <div className="flex flex-col items-center text-center space-y-2">
                      <div className="w-full flex items-center justify-between">
                        <span className="font-mono text-[10px] tracking-[0.16em] text-accent-primary">
                          SKLAND QR LOGIN
                        </span>
                        <Button size="sm" variant="ghost" onClick={startHoverQR} disabled={qrLoading}>
                          <RefreshCw className={`w-3 h-3 ${qrLoading ? 'animate-spin' : ''}`} />
                          刷新
                        </Button>
                      </div>
                      {qr?.qr_matrix?.length ? (
                        <QRMatrixSVG matrix={qr.qr_matrix} sizeClass="w-40 h-40" />
                      ) : (
                        <div className="w-40 h-40 rounded-control bg-surface-inset border border-line-subtle flex items-center justify-center text-xs text-ink-muted px-3">
                          {qrLoading ? '正在申请二维码...' : '悬停自动加载森空岛二维码'}
                        </div>
                      )}
                      <p className="text-[11px] text-ink-secondary">{qrStatus}</p>
                    </div>
                  ) : (
                    <div className="space-y-2.5">
                      <div className="border-b border-line-subtle pb-2">
                        <div className="font-mono text-[10px] tracking-[0.16em] text-accent-primary">
                          DOCTOR PROFILE
                        </div>
                        <div className="text-sm font-semibold text-ink-primary mt-0.5">
                          {accountLabel}
                        </div>
                        <div className="font-mono text-[11px] text-ink-muted">
                          UID: {currentRow?.game_uid || accounts?.game_uid || ping?.uid || '-'}
                        </div>
                      </div>

                      {accounts && accounts.accounts.length > 1 && (
                        <div className="space-y-1">
                          <div className="text-[11px] text-ink-muted">切换已保存账号</div>
                          <div className="max-h-28 overflow-y-auto space-y-1">
                            {accounts.accounts.map((row) => (
                              <button
                                key={row.uid}
                                type="button"
                                disabled={row.current}
                                onClick={() => void handleSwitchAccount(row.uid)}
                                className={`w-full flex items-center justify-between px-2 py-1.5 rounded-control text-xs border transition-colors ${
                                  row.current
                                    ? 'bg-accent-soft border-accent-primary/40 text-accent-primary'
                                    : 'bg-surface-inset border-line-subtle hover:border-line-strong text-ink-secondary'
                                }`}
                              >
                                <span className="truncate">
                                  {formatAccountDisplay(row.nick, row.game_uid, row.uid)}
                                </span>
                                {row.current && <UserCheck className="w-3.5 h-3.5 shrink-0" />}
                              </button>
                            ))}
                          </div>
                        </div>
                      )}

                      <div className="grid grid-cols-2 gap-1.5 pt-1">
                        <Button
                          size="sm"
                          variant="primary"
                          onClick={() => void syncRoster()}
                          disabled={syncingRoster}
                        >
                          <Download className="w-3 h-3" />
                          {syncingRoster ? '同步中...' : '同步名册'}
                        </Button>
                        <Button
                          size="sm"
                          onClick={() => {
                            setAccOpen(false);
                            setActiveTab('account');
                          }}
                        >
                          切换/管理
                        </Button>
                      </div>
                      <Button
                        size="sm"
                        variant="danger"
                        onClick={() => void handleLogout()}
                        className="w-full"
                      >
                        <LogOut className="w-3.5 h-3.5" />
                        退出账号
                      </Button>
                    </div>
                  )}
                </div>
              </div>
            )}
          </div>

          {/* 主题与外观接口按钮 */}
          <div className="relative">
            <button
              type="button"
              title="外观主题与排版密度"
              onClick={() => setThemeOpen((v) => !v)}
              className="w-8 h-8 rounded-control bg-surface-elevated border border-line-subtle hover:border-line-strong flex items-center justify-center text-ink-secondary hover:text-ink-primary transition-colors"
            >
              <Palette className="w-4 h-4" />
            </button>

            {themeOpen && (
              <div className="absolute right-0 top-full mt-2 w-60 bg-surface-panel border border-line-strong rounded-panel shadow-elevated p-3 space-y-2.5 z-50">
                <div className="font-mono text-[10px] tracking-[0.16em] text-accent-primary">
                  THEME &amp; DENSITY
                </div>
                <div className="space-y-1">
                  {themes.map((t) => (
                    <button
                      key={t.id}
                      type="button"
                      onClick={() => setTheme(t.id)}
                      className={`w-full text-left px-2.5 py-1.5 rounded-control text-xs border transition-colors ${
                        activeTheme.id === t.id
                          ? 'bg-accent-soft border-accent-primary/50 text-accent-primary font-medium'
                          : 'bg-surface-inset border-line-subtle text-ink-secondary hover:text-ink-primary'
                      }`}
                    >
                      {t.name}
                    </button>
                  ))}
                </div>
                <div className="flex gap-1 pt-1 border-t border-line-subtle">
                  <button
                    type="button"
                    onClick={() => setDensity('comfortable')}
                    className={`flex-1 py-1 text-[11px] rounded-control border ${
                      density === 'comfortable'
                        ? 'bg-accent-soft text-accent-primary border-accent-primary/40'
                        : 'bg-surface-inset text-ink-muted border-line-subtle'
                    }`}
                  >
                    舒展
                  </button>
                  <button
                    type="button"
                    onClick={() => setDensity('compact')}
                    className={`flex-1 py-1 text-[11px] rounded-control border ${
                      density === 'compact'
                        ? 'bg-accent-soft text-accent-primary border-accent-primary/40'
                        : 'bg-surface-inset text-ink-muted border-line-subtle'
                    }`}
                  >
                    紧凑
                  </button>
                </div>
              </div>
            )}
          </div>

          {/* 系统维护入口 */}
          <button
            type="button"
            title="环境自检与数据维护"
            onClick={() => setActiveTab(activeTab === 'bootstrap' ? 'stages' : 'bootstrap')}
            className={`w-8 h-8 rounded-control border flex items-center justify-center transition-colors ${
              activeTab === 'bootstrap'
                ? 'bg-accent-soft border-accent-primary text-accent-primary'
                : 'bg-surface-elevated border-line-subtle hover:border-line-strong text-ink-secondary hover:text-ink-primary'
            }`}
          >
            <SlidersHorizontal className="w-4 h-4" />
          </button>
        </div>
      </header>

      {/* 主工作区 */}
      <main className="flex-1 min-h-0 overflow-y-auto p-5 relative z-10">{children}</main>

      {/* 极简底部条：按博士要求仅保留程序版本号 */}
      <footer className="h-7 shrink-0 border-t border-line-subtle bg-surface-inset/90 px-5 flex items-center justify-end relative z-20">
        <span className="font-mono text-[10.5px] text-ink-muted">R.I.O.S. {APP_VERSION}</span>
      </footer>
    </div>
  );
};
