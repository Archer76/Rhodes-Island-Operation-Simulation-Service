import React, { useCallback, useEffect, useRef, useState } from 'react';
import { ArrowRight, Download, LogOut, QrCode, RefreshCw, UserCheck } from 'lucide-react';
import { api, type QRStartInfo } from '../../api';
import { Badge, Button, Card, EmptyState, QRMatrixSVG, SectionHeader } from '../../components';
import { useSession } from '../../shell/SessionContext';

export const AccountPage: React.FC = () => {
  const {
    ping,
    accounts,
    refreshAccount,
    roster,
    syncingRoster,
    syncRoster,
    setActiveTab,
  } = useSession();

  const [qr, setQR] = useState<QRStartInfo | null>(null);
  const [qrStatus, setQRStatus] = useState<string>('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pollTimer = useRef<number | null>(null);

  const stopPolling = useCallback(() => {
    if (pollTimer.current !== null) {
      window.clearInterval(pollTimer.current);
      pollTimer.current = null;
    }
  }, []);

  const refresh = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      await refreshAccount();
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  }, [refreshAccount]);

  useEffect(() => {
    void refresh();
    return () => {
      stopPolling();
      void api.account.cancelQRLogin().catch(() => {});
    };
  }, [refresh, stopPolling]);

  const handleStartQR = async () => {
    stopPolling();
    setError(null);
    setQRStatus('正在申请二维码...');
    try {
      const info = await api.account.startQRLogin();
      setQR(info);
      setQRStatus(info.text || '请使用森空岛 / 鹰角网络 App 扫码确认');
      pollTimer.current = window.setInterval(async () => {
        try {
          const res = await api.account.pollQRLogin();
          setQRStatus(res.text || `状态：${res.phase}`);
          if (res.phase === 'done') {
            stopPolling();
            setQR(null);
            await refresh();
          } else if (res.phase === 'expired' || res.phase === 'error') {
            stopPolling();
          }
        } catch (err) {
          stopPolling();
          setError(String(err));
        }
      }, 2200);
    } catch (e) {
      setError(String(e));
      setQRStatus('');
    }
  };

  const handleCancelQR = async () => {
    stopPolling();
    setQR(null);
    setQRStatus('');
    await api.account.cancelQRLogin().catch(() => {});
  };

  const handleActivate = async (uid: string) => {
    setError(null);
    try {
      await api.account.activate(uid);
      await refresh();
      await syncRoster();
    } catch (e) {
      setError(String(e));
    }
  };

  const handleLogout = async () => {
    setError(null);
    try {
      await api.account.logout();
      await refresh();
    } catch (e) {
      setError(String(e));
    }
  };

  const handleFill = async () => {
    setLoading(true);
    setError(null);
    try {
      await api.account.fillAccounts();
      await refresh();
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="space-y-5 max-w-5xl">
      <SectionHeader
        eyebrow="SKLAND // ACCOUNT & ROSTER"
        title="森空岛账号与干员名册"
        subtitle="管理本机凭据、扫码登录并同步当前账号的干员练度名册。"
        actions={
          <>
            <Button onClick={refresh} disabled={loading}>
              <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新状态
            </Button>
            <Button variant="primary" onClick={() => void syncRoster()} disabled={syncingRoster}>
              <Download className="w-3.5 h-3.5" />
              {syncingRoster ? '正在同步名册...' : '同步干员名册'}
            </Button>
          </>
        }
      />

      {error && (
        <Card className="border-status-danger bg-status-danger-soft text-status-danger text-xs">
          {error}
        </Card>
      )}

      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        <Card className="space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold text-ink-primary">本机凭据与账号</h3>
            {ping && (
              <Badge
                tone={
                  ping.cred_state === 'cred'
                    ? 'ok'
                    : ping.cred_state === 'hgtoken'
                    ? 'warn'
                    : 'neutral'
                }
              >
                {ping.cred_state === 'cred'
                  ? '凭据就绪'
                  : ping.cred_state === 'hgtoken'
                  ? '待铸造 cred'
                  : '未登录'}
              </Badge>
            )}
          </div>

          {accounts && accounts.accounts.length > 0 ? (
            <div className="space-y-2">
              {accounts.accounts.map((row) => (
                <div
                  key={row.uid}
                  className="flex items-center justify-between gap-2 p-2.5 rounded-control bg-surface-inset border border-line-subtle"
                >
                  <div className="min-w-0">
                    <div className="text-sm text-ink-primary font-medium truncate">
                      {row.nick || row.uid}
                    </div>
                    <div className="text-[11px] font-mono text-ink-muted truncate">
                      UID: {row.game_uid || row.uid}
                    </div>
                  </div>
                  {row.current ? (
                    <Badge tone="ok">
                      <UserCheck className="w-3 h-3" />
                      当前账号
                    </Badge>
                  ) : (
                    <Button size="sm" onClick={() => handleActivate(row.uid)}>
                      切换
                    </Button>
                  )}
                </div>
              ))}
            </div>
          ) : (
            <EmptyState title="尚未保存森空岛账号" description="请使用右侧扫码登录获取凭据。" />
          )}

          <div className="flex flex-wrap gap-2 pt-2 border-t border-line-subtle">
            <Button size="sm" onClick={handleFill} disabled={loading}>
              补全昵称与 UID
            </Button>
            <Button size="sm" variant="danger" onClick={handleLogout}>
              <LogOut className="w-3.5 h-3.5" />
              退出当前账号
            </Button>
          </div>
        </Card>

        <Card className="space-y-3 flex flex-col items-center justify-center text-center">
          <div className="w-full flex items-center justify-between">
            <h3 className="text-sm font-semibold text-ink-primary">森空岛扫码登录</h3>
            {qr ? (
              <Button size="sm" variant="ghost" onClick={handleCancelQR}>
                取消扫码
              </Button>
            ) : (
              <Button size="sm" variant="primary" onClick={handleStartQR}>
                <QrCode className="w-3.5 h-3.5" />
                生成二维码
              </Button>
            )}
          </div>

          {qr?.qr_matrix?.length ? (
            <div className="py-2 flex flex-col items-center gap-2">
              <QRMatrixSVG matrix={qr.qr_matrix} sizeClass="w-48 h-48" />
              <p className="text-xs text-ink-secondary">{qrStatus}</p>
            </div>
          ) : (
            <div className="py-8 text-xs text-ink-muted">
              {qrStatus || '点击右上角「生成二维码」发起常驻扫码登录会话。'}
            </div>
          )}
        </Card>
      </div>

      <Card className="flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex items-center gap-2">
            <span className="text-sm font-semibold text-ink-primary">当前干员名册</span>
            <Badge tone={roster ? 'ok' : 'neutral'}>
              {roster ? `干员数量：${roster.count}人（来源：${roster.source}）` : '未同步'}
            </Badge>
          </div>
          {roster && (
            <p className="text-xs font-mono text-ink-muted break-all">
              {roster.path} {roster.note ? `· ${roster.note}` : ''}
            </p>
          )}
        </div>
        <Button variant="primary" onClick={() => setActiveTab('squad')} disabled={!roster}>
          前往 02 编队配置
          <ArrowRight className="w-3.5 h-3.5" />
        </Button>
      </Card>
    </div>
  );
};
