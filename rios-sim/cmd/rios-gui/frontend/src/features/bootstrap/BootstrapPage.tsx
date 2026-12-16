import React, { useCallback, useEffect, useRef, useState } from 'react';
import { FolderOpen, RefreshCw, Wrench } from 'lucide-react';
import { api, type CheckItem, type SetupStep, type UpdateInfo } from '../../api';
import { Badge, Button, Card, LogConsole, SectionHeader } from '../../components';

export const BootstrapPage: React.FC = () => {
  const [checks, setChecks] = useState<CheckItem[]>([]);
  const [plan, setPlan] = useState<SetupStep[]>([]);
  const [updates, setUpdates] = useState<UpdateInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [busyTask, setBusyTask] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [logs, setLogs] = useState<Array<{ id: number; stream?: string; text: string }>>([]);
  const logSeq = useRef(1);

  const appendLog = useCallback((text: string, stream = 'stdout') => {
    setLogs((prev) => [...prev.slice(-400), { id: logSeq.current++, stream, text }]);
  }, []);

  const refresh = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [c, p] = await Promise.all([api.bootstrap.preflight(), api.bootstrap.setupPlan()]);
      setChecks(c ?? []);
      setPlan(p ?? []);
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
    const unsub = api.bootstrap.onLog((ev) => {
      appendLog(`[${ev.step}] ${ev.line}`, ev.stream);
    });
    return () => unsub();
  }, [refresh, appendLog]);

  const handleCheckUpdates = async () => {
    setCheckingUpdate(true);
    setError(null);
    try {
      const info = await api.bootstrap.checkUpdates();
      setUpdates(info);
      const actions = info.actions ?? [];
      if (info.checked && (info.data_update || info.pack_update || actions.length > 0)) {
        setBusyTask('auto-update');
        if (info.data_update || actions.includes('rebuild')) {
          appendLog('检测到游戏数据更新，正在自动下载并重建本地数据库...');
          await api.bootstrap.runRebuildData();
        }
        if (info.pack_update || actions.includes('pack')) {
          appendLog('检测到数据包更新，正在自动拉取最新数据包...');
          await api.bootstrap.fetchLatestDatapack();
        }
        appendLog('资源更新全部完成。');
        await refresh();
        const refreshed = await api.bootstrap.checkUpdates().catch(() => info);
        setUpdates(refreshed);
      }
    } catch (e) {
      const msg = String(e);
      setError(msg);
      appendLog(msg, 'stderr');
    } finally {
      setBusyTask(null);
      setCheckingUpdate(false);
    }
  };

  const handleRebuild = async () => {
    setBusyTask('rebuild');
    setError(null);
    appendLog('开始重建派生库（tools/rebuild_data.py）...');
    try {
      await api.bootstrap.runRebuildData();
      appendLog('派生库重建完成。');
      await refresh();
    } catch (e) {
      const msg = String(e);
      setError(msg);
      appendLog(msg, 'stderr');
    } finally {
      setBusyTask(null);
    }
  };

  const handleInstallDatapack = async () => {
    setError(null);
    try {
      const path = await api.bootstrap.browseDatapackFile();
      if (!path) return;
      setBusyTask('datapack');
      appendLog(`开始装入离线数据包：${path}`);
      await api.bootstrap.installDatapack(path);
      appendLog('离线数据包装入完成。');
      await refresh();
    } catch (e) {
      const msg = String(e);
      setError(msg);
      appendLog(msg, 'stderr');
    } finally {
      setBusyTask(null);
    }
  };

  return (
    <div className="space-y-5 max-w-5xl">
      <SectionHeader
        eyebrow="SYSTEM // PREFLIGHT & DATA"
        title="环境自检与数据更新"
        subtitle="检查推演引擎、Python 环境、游戏基础数据与本地数据库状态，并管理资源更新。"
        actions={
          <>
            <Button onClick={handleCheckUpdates} disabled={checkingUpdate || busyTask !== null}>
              <RefreshCw className={`w-3.5 h-3.5 ${checkingUpdate ? 'animate-spin' : ''}`} />
              检查更新
            </Button>
            <Button variant="primary" onClick={refresh} disabled={loading}>
              <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
              重新自检
            </Button>
          </>
        }
      />

      {error && (
        <Card className="border-status-danger bg-status-danger-soft text-status-danger text-sm">
          {error}
        </Card>
      )}

      {/* 自检清单 */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        {checks.map((item) => {
          const tone = item.ok ? 'ok' : item.fatal ? 'danger' : item.blocks ? 'warn' : 'info';
          const label = item.ok ? '就绪' : item.fatal ? '致命缺件' : item.blocks ? '阻塞' : '待办';
          return (
            <Card key={item.name} className="space-y-2">
              <div className="flex items-center justify-between gap-2">
                <span className="text-sm font-medium text-ink-primary">{item.name}</span>
                <Badge tone={tone}>{label}</Badge>
              </div>
              <p className="text-xs text-ink-secondary font-mono whitespace-pre-wrap break-all">
                {item.detail}
              </p>
              {!item.ok && item.fix && (
                <p className="text-xs text-ink-muted whitespace-pre-wrap border-t border-line-subtle pt-2">
                  {item.fix}
                </p>
              )}
            </Card>
          );
        })}
      </div>

      {/* 初始化待办与数据操作 */}
      <Card className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-sm font-medium text-ink-primary">数据初始化与维护</h3>
            <p className="text-xs text-ink-muted">
              {plan.length === 0 ? '核心运行环境均已就绪。' : `当前有 ${plan.length} 项待补齐步骤。`}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Button onClick={handleInstallDatapack} disabled={busyTask !== null}>
              <FolderOpen className="w-3.5 h-3.5" />
              装入离线数据包
            </Button>
            <Button variant="primary" onClick={handleRebuild} disabled={busyTask !== null}>
              <Wrench className="w-3.5 h-3.5" />
              {busyTask === 'rebuild' ? '正在建库...' : '重建派生库'}
            </Button>
          </div>
        </div>

        {plan.length > 0 && (
          <div className="space-y-1.5 border-t border-line-subtle pt-3">
            {plan.map((step) => (
              <div key={step.key} className="flex items-start gap-2 text-xs">
                <Badge tone="warn">{step.key}</Badge>
                <div>
                  <span className="text-ink-primary font-medium">{step.what}</span>
                  <span className="text-ink-muted ml-2">{step.why}</span>
                </div>
              </div>
            ))}
          </div>
        )}

        {updates && (
          <div className="border-t border-line-subtle pt-3 text-xs space-y-1">
            <div className="flex items-center gap-2">
              <span className="text-ink-secondary font-medium">更新检查结果：</span>
              <Badge tone={updates.data_update || updates.pack_update ? 'warn' : 'ok'}>
                {updates.data_update || updates.pack_update ? '发现新版本' : '已是最新'}
              </Badge>
            </div>
            {updates.note && <p className="text-ink-muted">{updates.note}</p>}
            <div className="font-mono text-ink-muted">
              数据：本地 {updates.data_local || '-'} / 远端 {updates.data_remote || '-'} · 数据包：本地{' '}
              {updates.pack_local || '-'} / 最新 {updates.pack_latest || '-'}
            </div>
          </div>
        )}

        <LogConsole lines={logs} emptyText="执行建库或装入数据包后，将在此实时显示子进程日志。" />
      </Card>
    </div>
  );
};
