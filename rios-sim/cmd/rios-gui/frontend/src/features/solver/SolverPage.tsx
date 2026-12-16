import React, { useEffect, useRef, useState } from 'react';
import { Square } from 'lucide-react';
import { api, type ProgressSnapshot, type SolveEvent } from '../../api';
import {
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  LogConsole,
  SectionHeader,
  TacticalActionButton,
} from '../../components';
import { useSession } from '../../shell/SessionContext';

function formatSnapshotLine(depthCap: number, s: ProgressSnapshot): string {
  const parts: string[] = [];
  const elapsed = typeof s.elapsed_seconds === 'number' ? `${s.elapsed_seconds.toFixed(1)}s` : '';
  if (elapsed) parts.push(`[${elapsed}]`);
  if (s.phase) parts.push(s.phase);
  if (s.depth > 0 || s.max_depth > 0) {
    parts.push(`层 ${s.depth}/${s.max_depth || depthCap}`);
  }
  if (s.total > 0) {
    parts.push(`进度 ${s.completed}/${s.total}`);
  } else if (s.completed > 0) {
    parts.push(`已完成 ${s.completed}`);
  }
  if (s.evaluated > 0) {
    parts.push(`累计模拟 ${s.evaluated}`);
  }
  if (s.kept > 0) {
    parts.push(`保留 ${s.kept}`);
  }
  if (s.candidates > 0 && s.total === 0) {
    parts.push(`候选 ${s.candidates}`);
  }
  if (s.best_line) {
    parts.push(`当前最优 ${s.best_stars}★ (${s.best_line})`);
  } else if (s.best_stars > 0) {
    parts.push(`当前最优 ${s.best_stars}★`);
  }
  if (s.message) {
    parts.push(`— ${s.message}`);
  }
  return parts.join(' · ');
}

export const SolverPage: React.FC = () => {
  const {
    selectedStage,
    stagePrep,
    roster,
    squad,
    squadMode,
    support,
    solveResult,
    setSolveResult,
    setActiveTab,
  } = useSession();

  const [perOp, setPerOp] = useState(4);
  const [beam, setBeam] = useState(4);
  const [ladder, setLadder] = useState<number[]>([4, 6, 8]);
  const [running, setRunning] = useState(false);
  const [activeTaskId, setActiveTaskId] = useState<number | null>(null);
  const [currentDepth, setCurrentDepth] = useState<number>(0);
  const [snapshot, setSnapshot] = useState<ProgressSnapshot | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [logs, setLogs] = useState<Array<{ id: number; stream?: string; text: string }>>([]);
  const logSeq = useRef(1);

  const pushLog = (text: string, stream = 'stdout') => {
    setLogs((prev) => [...prev.slice(-600), { id: logSeq.current++, stream, text }]);
  };

  useEffect(() => {
    const limit = stagePrep?.options?.character_limit || 12;
    api.solver
      .depthLadder(limit)
      .then((res) => {
        if (res?.length) setLadder(res);
      })
      .catch(() => {});
  }, [stagePrep]);

  useEffect(() => {
    const unsub = api.solver.onEvent((ev: SolveEvent) => {
      if (activeTaskId !== null && ev.task_id !== activeTaskId) return;

      if (ev.kind === 'round_start') {
        setCurrentDepth(ev.depth);
        setSnapshot(null);
        pushLog(`━━ 开始第 ${ev.round + 1} 轮阶梯推演（深度上限 ${ev.depth} 人）━━`);
      } else if (ev.kind === 'progress' && ev.snapshot) {
        setSnapshot(ev.snapshot);
        const formatted = formatSnapshotLine(ev.depth, ev.snapshot);
        if (formatted) {
          pushLog(formatted);
        }
      } else if (ev.kind === 'round_done') {
        if (ev.error) {
          pushLog(`第 ${ev.round + 1} 轮出错：${ev.error}`, 'stderr');
        } else if (ev.result) {
          if (ev.result.steps?.length) {
            for (const st of ev.result.steps) {
              const who = st.who?.length ? ` [${st.who.join(' / ')}]` : '';
              pushLog(
                `  ↳ 层 ${st.depth}：尝试 ${st.tried} · 保留 ${st.kept} · ${st.stars}★${who}${st.line ? ` · ${st.line}` : ''}`
              );
            }
          }
          pushLog(
            `第 ${ev.round + 1} 轮完成：${ev.result.stars}★（累计模拟 ${ev.result.evaluated} 态，状态 ${ev.result.status || 'ok'}）${ev.result.note ? ` · ${ev.result.note}` : ''}`
          );
          setSolveResult(ev.result);
        }
      } else if (ev.kind === 'finished') {
        setRunning(false);
        if (ev.result) {
          setSolveResult(ev.result);
          pushLog(`━━ 阶梯推演结束，最终采用方案：${ev.result.stars}★ ━━`);
        }
      } else if (ev.kind === 'error') {
        setRunning(false);
        setError(ev.error || '推演过程发生未知错误');
        pushLog(ev.error || '推演失败', 'stderr');
      }
    });
    return () => unsub();
  }, [activeTaskId, setSolveResult]);

  const handleStart = async () => {
    if (!selectedStage || !roster) return;
    setError(null);
    setLogs([]);
    setSnapshot(null);

    try {
      const preview = await api.solver.previewPool(squad, squadMode, roster);
      if (!preview.pool || preview.pool.length === 0) {
        setError(preview.note || '人选池为空，无法发起解算。');
        return;
      }
      setRunning(true);
      const taskId = await api.solver.startSolve({
        level_id: selectedStage.level_id,
        roster_path: roster.path,
        difficulty: selectedStage.difficulty || 'NORMAL',
        pool: preview.pool,
        per_op: perOp,
        beam,
        support: support.trim() || undefined,
        deploy_limit: stagePrep?.options?.character_limit || 12,
        ladder,
      });
      setActiveTaskId(taskId);
      pushLog(
        `已启动解算任务 #${taskId}（${selectedStage.code} ${selectedStage.name}，人选池 ${preview.pool.length} 人：${preview.pool.slice(0, 8).join('、')}${preview.pool.length > 8 ? '…' : ''}）`
      );
    } catch (e) {
      setRunning(false);
      setError(String(e));
    }
  };

  const handleCancel = async () => {
    await api.solver.cancelSolve().catch(() => {});
    setRunning(false);
    pushLog('已请求中止当前解算任务。', 'stderr');
  };

  if (!selectedStage || !roster) {
    return (
      <div className="max-w-3xl">
        <SectionHeader
          eyebrow="03 // SOLVE"
          title="战术推演"
          subtitle="按阶梯深度自动搜索三星通关打法，并实时输出搜索明细。"
        />
        <EmptyState
          title="推演前置条件未就绪"
          description="请先在「01 关卡目录」选择目标关卡，并确保右上角账号已同步干员名册。"
          action={
            <div className="flex gap-2">
              {!selectedStage && (
                <Button variant="primary" onClick={() => setActiveTab('stages')}>
                  选择关卡
                </Button>
              )}
              {!roster && (
                <Button variant="secondary" onClick={() => setActiveTab('account')}>
                  登录并同步名册
                </Button>
              )}
            </div>
          }
        />
      </div>
    );
  }

  return (
    <div className="h-full flex gap-4 min-h-0">
      {/* 左侧主视窗：实时指标摘要 + 详细实时日志 */}
      <section className="flex-1 min-w-0 flex flex-col gap-4 min-h-0">
        <Card className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="font-mono text-[10px] tracking-[0.2em] text-accent-primary">
                TACTICAL SOLVER // {selectedStage.code}
              </div>
              <h2 className="text-lg font-bold text-ink-primary mt-0.5">
                {selectedStage.code} {selectedStage.name}
              </h2>
            </div>
            <Badge tone={running ? 'info' : solveResult ? 'ok' : 'neutral'}>
              {running && (
                <span className="w-2 h-2 rounded-full bg-accent-primary animate-pulse" />
              )}
              {running
                ? `推演中 · 深度上限 ${currentDepth} 人`
                : solveResult
                ? `已完成 · ${solveResult.stars}★`
                : '待命'}
            </Badge>
          </div>

          {/* 实时搜索指标带（取代进度条） */}
          <div className="grid grid-cols-2 sm:grid-cols-5 gap-2 pt-1">
            <div className="bg-surface-inset border border-line-subtle rounded-control px-3 py-2">
              <div className="text-[10px] text-ink-muted">当前阶段 / 层深</div>
              <div className="font-mono text-sm font-semibold text-ink-primary mt-0.5 truncate">
                {snapshot
                  ? `${snapshot.phase || 'search'} · ${snapshot.depth}/${snapshot.max_depth || currentDepth}`
                  : running
                  ? `初始化 · 0/${currentDepth}`
                  : '-'}
              </div>
            </div>
            <div className="bg-surface-inset border border-line-subtle rounded-control px-3 py-2">
              <div className="text-[10px] text-ink-muted">本层完成 / 总数</div>
              <div className="font-mono text-sm font-semibold text-ink-primary mt-0.5">
                {snapshot ? `${snapshot.completed} / ${snapshot.total || '-'}` : '-'}
              </div>
            </div>
            <div className="bg-surface-inset border border-line-subtle rounded-control px-3 py-2">
              <div className="text-[10px] text-ink-muted">累计模拟态</div>
              <div className="font-mono text-sm font-semibold text-accent-primary mt-0.5">
                {snapshot?.evaluated ?? solveResult?.evaluated ?? 0}
              </div>
            </div>
            <div className="bg-surface-inset border border-line-subtle rounded-control px-3 py-2">
              <div className="text-[10px] text-ink-muted">当前最优</div>
              <div className="font-mono text-sm font-semibold text-status-ok mt-0.5">
                {snapshot ? `${snapshot.best_stars}★` : solveResult ? `${solveResult.stars}★` : '-'}
              </div>
            </div>
            <div className="bg-surface-inset border border-line-subtle rounded-control px-3 py-2">
              <div className="text-[10px] text-ink-muted">已耗时</div>
              <div className="font-mono text-sm font-semibold text-ink-primary mt-0.5">
                {snapshot ? `${snapshot.elapsed_seconds.toFixed(1)}s` : '-'}
              </div>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 pt-1 border-t border-line-subtle font-mono text-[11px] text-ink-muted">
            <span>
              LADDER:{' '}
              {ladder.map((d, i) => (
                <span key={d}>
                  {i > 0 && ' → '}
                  <span className={running && currentDepth === d ? 'text-accent-primary font-bold' : ''}>
                    {d}人
                  </span>
                </span>
              ))}
            </span>
            {snapshot?.best_line && (
              <span className="text-ink-secondary truncate max-w-md">{snapshot.best_line}</span>
            )}
          </div>
        </Card>

        {error && (
          <Card className="border-status-danger bg-status-danger-soft text-status-danger text-xs">
            {error}
          </Card>
        )}

        <Card className="flex-1 min-h-0 flex flex-col space-y-2">
          <div className="flex items-center justify-between">
            <span className="font-mono text-[10px] tracking-[0.18em] text-ink-muted">
              LIVE STREAM // 实时解算详情
            </span>
            <span className="font-mono text-[10px] text-ink-muted">{logs.length} 条记录</span>
          </div>
          <LogConsole
            lines={logs}
            emptyText="点击右侧「开始阶梯推演」后，将在此实时输出每一层的模拟计数、束搜索保留与最优战况。"
            maxHeightClass="flex-1 min-h-[260px]"
          />
        </Card>
      </section>

      {/* 右栏：参数与行动控制抽屉 */}
      <aside className="w-[340px] shrink-0 bg-surface-panel/95 border border-line-strong rounded-panel flex flex-col min-h-0 overflow-hidden">
        <div className="h-[2.5px] w-full bg-accent-primary shrink-0" />
        <div className="p-5 flex-1 flex flex-col space-y-4">
          <div>
            <div className="font-mono text-[10px] tracking-[0.2em] text-accent-primary">
              SOLVER PARAMS
            </div>
            <h3 className="text-lg font-bold text-ink-primary mt-0.5">推演参数</h3>
          </div>

          <div className="space-y-1.5">
            <label className="text-xs text-ink-muted">单人候选位（per_op）</label>
            <Input
              type="number"
              min={1}
              max={16}
              value={perOp}
              disabled={running}
              onChange={(e) => setPerOp(Math.max(1, Number(e.target.value) || 1))}
            />
          </div>

          <div className="space-y-1.5">
            <label className="text-xs text-ink-muted">束搜索宽度（beam）</label>
            <Input
              type="number"
              min={1}
              max={32}
              value={beam}
              disabled={running}
              onChange={(e) => setBeam(Math.max(1, Number(e.target.value) || 1))}
            />
          </div>

          <div className="space-y-1.5">
            <label className="text-xs text-ink-muted">自动加深阶梯</label>
            <div className="flex flex-wrap gap-1.5 bg-surface-inset border border-line-subtle rounded-control p-2.5">
              {ladder.map((d) => (
                <Badge key={d} tone={running && currentDepth === d ? 'accent' : 'neutral'}>
                  {d}人
                </Badge>
              ))}
            </div>
          </div>

          <div className="mt-auto pt-4 border-t border-line-subtle space-y-2.5">
            {running ? (
              <Button variant="danger" className="w-full py-3" onClick={handleCancel}>
                <Square className="w-4 h-4" />
                中止当前推演
              </Button>
            ) : (
              <TacticalActionButton
                eyebrow="EXECUTE // SOLVER"
                title="开始阶梯推演"
                onClick={() => void handleStart()}
              />
            )}

            {solveResult && !running && (
              <Button
                variant="secondary"
                className="w-full py-2.5 text-xs"
                onClick={() => setActiveTab('result')}
              >
                前往 04 战报与导出 →
              </Button>
            )}
          </div>
        </div>
      </aside>
    </div>
  );
};
