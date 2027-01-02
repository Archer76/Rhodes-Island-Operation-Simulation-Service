import React, { useEffect, useState } from 'react';
import { AlertTriangle, CheckCircle2, FolderOpen } from 'lucide-react';
import { api, type ExportResult, type ResultInspection } from '../../api';
import {
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  SectionHeader,
  TacticalActionButton,
} from '../../components';
import { useSession } from '../../shell/SessionContext';

export const ResultPage: React.FC = () => {
  const { selectedStage, roster, squad, support, solveResult, setActiveTab } = useSession();

  const [inspection, setInspection] = useState<ResultInspection | null>(null);
  const [guidesDir, setGuidesDir] = useState('');
  const [exporting, setExporting] = useState(false);
  const [exportResult, setExportResult] = useState<ExportResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api.workspace
      .getGuidesDir()
      .then((dir) => setGuidesDir(dir))
      .catch(() => {});
  }, []);

  useEffect(() => {
    if (!solveResult) {
      setInspection(null);
      return;
    }
    const planRaw = solveResult.plan ? JSON.stringify(solveResult.plan) : '';
    const verdictRaw = solveResult.verdict ? JSON.stringify(solveResult.verdict) : '';
    api.solver
      .inspectResult(
        planRaw,
        roster?.path ?? '',
        solveResult.status || '',
        solveResult.placeholders ?? [],
        verdictRaw
      )
      .then((res) => setInspection(res))
      .catch((e) => setError(String(e)));
  }, [solveResult, roster]);

  const handleBrowseGuidesDir = async () => {
    try {
      const dir = await api.workspace.browseGuidesDir();
      if (dir) setGuidesDir(dir);
    } catch (e) {
      setError(String(e));
    }
  };

  const handleSaveGuidesDir = async () => {
    if (!guidesDir.trim()) return;
    try {
      const saved = await api.workspace.setGuidesDir(guidesDir);
      setGuidesDir(saved);
    } catch (e) {
      setError(String(e));
    }
  };

  const handleExport = async () => {
    if (!selectedStage || !solveResult || !roster) return;
    setExporting(true);
    setError(null);
    try {
      const res = await api.solver.exportMAA({
        level_id: selectedStage.level_id,
        stage_code: selectedStage.code,
        difficulty: selectedStage.difficulty || 'NORMAL',
        roster_path: roster.path,
        guides_dir: guidesDir,
        squad_names: squad,
        support: support.trim() || undefined,
        status: solveResult.status || '',
        placeholders: solveResult.placeholders ?? [],
        plan: solveResult.plan,
        verdict: solveResult.verdict,
      });
      setExportResult(res);
    } catch (e) {
      setError(String(e));
    } finally {
      setExporting(false);
    }
  };

  if (!solveResult) {
    return (
      <div className="max-w-3xl">
        <SectionHeader
          eyebrow="04 // EXPORT"
          title="战报与 MAA 导出"
          subtitle="复核战斗判决、机制完整性与实际出场干员配置。"
        />
        <EmptyState
          title="暂无可审阅的推演结果"
          description="请先在「03 战术推演」中解算当前关卡。"
          action={
            <Button variant="primary" onClick={() => setActiveTab('solver')}>
              前往战术推演
            </Button>
          }
        />
      </div>
    );
  }

  const verdict = inspection?.verdict;
  const blocked = inspection?.blocked ?? false;

  return (
    <div className="space-y-4 max-w-5xl">
      <SectionHeader
        eyebrow="04 // VERDICT & EXPORT"
        title="战报审阅与 MAA 导出"
        subtitle={
          selectedStage
            ? `${selectedStage.code} ${selectedStage.name} · 评估状态数 ${solveResult.evaluated}`
            : undefined
        }
      />

      {error && (
        <Card className="border-status-danger bg-status-danger-soft text-status-danger text-xs">
          {error}
        </Card>
      )}

      {blocked && (
        <Card className="border-status-danger bg-status-danger-soft space-y-2">
          <div className="flex items-center gap-2 text-status-danger font-semibold text-sm">
            <AlertTriangle className="w-4 h-4" />
            <span>机制未完成，未产生可靠战斗判决；MAA 导出已禁用</span>
          </div>
          {inspection?.gaps_text && (
            <pre className="text-xs font-mono text-ink-primary whitespace-pre-wrap overflow-x-auto bg-surface-inset/80 p-3 rounded-control">
              {inspection.gaps_text}
            </pre>
          )}
        </Card>
      )}

      {/* 大数字战报指标带 */}
      <div className="grid grid-cols-2 md:grid-cols-5 gap-3">
        <Card>
          <div className="text-[11px] text-ink-muted">评星</div>
          <div className="text-2xl font-mono font-bold text-accent-primary mt-1">
            {inspection?.stars ?? solveResult.stars} ★
          </div>
          <div className="h-[2px] w-10 bg-accent-primary mt-2" />
        </Card>
        <Card>
          <div className="text-[11px] text-ink-muted">击杀 / 漏怪</div>
          <div className="text-2xl font-mono font-bold text-ink-primary mt-1">
            {verdict ? `${verdict.kills} / ${verdict.leaks}` : '-'}
          </div>
          <div className="h-[2px] w-10 bg-status-ok mt-2" />
        </Card>
        <Card>
          <div className="text-[11px] text-ink-muted">剩余生命</div>
          <div className="text-2xl font-mono font-bold text-ink-primary mt-1">
            {verdict ? verdict.life : '-'}
          </div>
          <div className="h-[2px] w-10 bg-status-warn mt-2" />
        </Card>
        <Card>
          <div className="text-[11px] text-ink-muted">战斗耗时</div>
          <div className="text-2xl font-mono font-bold text-ink-primary mt-1">
            {verdict ? `${verdict.elapsed.toFixed(1)}s` : '-'}
          </div>
          <div className="h-[2px] w-10 bg-line-strong mt-2" />
        </Card>
        <Card>
          <div className="text-[11px] text-ink-muted">总输出</div>
          <div className="text-2xl font-mono font-bold text-ink-primary mt-1">
            {verdict ? Math.round(verdict.damage_dealt).toLocaleString() : '-'}
          </div>
          <div className="h-[2px] w-10 bg-accent-deep mt-2" />
        </Card>
      </div>

      {/* 出场干员 */}
      <Card className="space-y-3">
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-semibold text-ink-primary">实际出场干员</h3>
          {inspection?.brief && <span className="text-xs text-ink-muted">{inspection.brief}</span>}
        </div>
        {inspection?.operators?.length ? (
          <div className="flex flex-wrap gap-2">
            {inspection.operators.map((op, idx) => (
              <Badge key={`${op.name}-${idx}`} tone="accent" className="py-1 px-2.5">
                <span>{op.name}</span>
                {op.skill ? <span className="font-mono">· 技能{op.skill}</span> : null}
                {op.module ? <span className="font-mono">· {op.module}</span> : null}
              </Badge>
            ))}
          </div>
        ) : (
          <p className="text-xs text-ink-muted">暂无干员明细。</p>
        )}
      </Card>

      {/* MAA 输出目录与导出行动 */}
      <Card className="space-y-3">
        <label className="text-xs text-ink-muted">
          MAA 作业输出目录（保存在 ~/.rios/tui.json，与 TUI 共用）
        </label>
        <div className="flex gap-2">
          <Input value={guidesDir} onChange={(e) => setGuidesDir(e.target.value)} />
          <Button onClick={handleBrowseGuidesDir}>
            <FolderOpen className="w-3.5 h-3.5" />
            浏览
          </Button>
          <Button onClick={handleSaveGuidesDir}>保存路径</Button>
        </div>

        <div className="pt-2 max-w-sm">
          <TacticalActionButton
            eyebrow="EXPORT // MAA JSON"
            title={exporting ? '正在导出作业...' : '导出 MAA 作业'}
            onClick={() => void handleExport()}
            disabled={exporting || blocked || !selectedStage || !roster}
          />
        </div>
      </Card>

      {exportResult && (
        <Card className="border-status-ok bg-status-ok-soft space-y-1">
          <div className="flex items-center gap-2 text-status-ok font-semibold text-sm">
            <CheckCircle2 className="w-4 h-4" />
            <span>MAA 作业已成功导出</span>
          </div>
          <p className="text-xs font-mono text-ink-primary break-all">{exportResult.output_path}</p>
        </Card>
      )}
    </div>
  );
};
