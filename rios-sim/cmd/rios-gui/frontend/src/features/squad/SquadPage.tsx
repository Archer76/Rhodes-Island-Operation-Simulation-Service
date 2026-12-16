import React, { useEffect, useMemo, useState } from 'react';
import { Search, Trash2 } from 'lucide-react';
import { api, type PoolPreview } from '../../api';
import {
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  SectionHeader,
  SelectedCornerBadge,
  TacticalActionButton,
} from '../../components';
import { useSession } from '../../shell/SessionContext';

const PROFESSIONS = [
  { key: 'ALL', label: '全部' },
  { key: 'PIONEER', label: '先锋' },
  { key: 'WARRIOR', label: '近卫' },
  { key: 'TANK', label: '重装' },
  { key: 'SNIPER', label: '狙击' },
  { key: 'CASTER', label: '术师' },
  { key: 'MEDIC', label: '医疗' },
  { key: 'SUPPORT', label: '辅助' },
  { key: 'SPECIAL', label: '特种' },
];

export const SquadPage: React.FC = () => {
  const { roster, squad, setSquad, squadMode, setSquadMode, support, setSupport, setActiveTab } =
    useSession();

  const [profession, setProfession] = useState('ALL');
  const [search, setSearch] = useState('');
  const [poolPreview, setPoolPreview] = useState<PoolPreview | null>(null);

  const filteredOps = useMemo(() => {
    if (!roster?.operators) return [];
    const kw = search.trim().toLowerCase();
    return [...roster.operators]
      .filter((op) => (profession === 'ALL' ? true : op.profession === profession))
      .filter((op) =>
        kw
          ? op.name.toLowerCase().includes(kw) ||
            op.char_id.toLowerCase().includes(kw) ||
            op.sub_profession.toLowerCase().includes(kw)
          : true
      )
      .sort((a, b) => {
        if (a.elite !== b.elite) return b.elite - a.elite;
        if (a.level !== b.level) return b.level - a.level;
        return a.char_id.localeCompare(b.char_id);
      });
  }, [roster, profession, search]);

  useEffect(() => {
    if (!roster) {
      setPoolPreview(null);
      return;
    }
    let cancelled = false;
    api.solver
      .previewPool(squad, squadMode, roster)
      .then((res) => {
        if (!cancelled) setPoolPreview(res);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [squad, squadMode, roster]);

  const toggleOp = (name: string) => {
    setSquad((prev) =>
      prev.includes(name) ? prev.filter((item) => item !== name) : [...prev, name]
    );
  };

  if (!roster) {
    return (
      <div className="max-w-3xl">
        <SectionHeader
          eyebrow="02 // SQUAD"
          title="编队配置"
          subtitle="从干员名册中勾选偏好人选、模式与助战。"
        />
        <EmptyState
          title="尚未同步干员名册"
          description="请将鼠标悬停在右上角账号栏扫码登录或同步名册，或点击下方前往账号管理页。"
          action={
            <Button variant="primary" onClick={() => setActiveTab('account')}>
              前往账号与名册管理
            </Button>
          }
        />
      </div>
    );
  }

  return (
    <div className="h-full flex gap-4 min-h-0">
      {/* 左侧主区：职业筛选 + 干员卡片网格 */}
      <section className="flex-1 min-w-0 flex flex-col gap-3 min-h-0">
        <div className="shrink-0 bg-surface-panel border border-line-subtle rounded-panel px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap gap-1">
            {PROFESSIONS.map((p) => (
              <button
                key={p.key}
                type="button"
                onClick={() => setProfession(p.key)}
                className={`px-2.5 py-1 rounded-full text-xs border transition-colors ${
                  profession === p.key
                    ? 'bg-accent-soft border-accent-primary text-accent-primary font-semibold'
                    : 'bg-surface-elevated border-line-subtle text-ink-secondary hover:text-ink-primary'
                }`}
              >
                {p.label}
              </button>
            ))}
          </div>
          <div className="relative w-56">
            <Search className="w-3.5 h-3.5 text-ink-muted absolute left-2.5 top-1/2 -translate-y-1/2" />
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="搜索干员名 / 子职业..."
              className="pl-8 text-xs py-1.5"
            />
          </div>
        </div>

        <div className="flex-1 overflow-y-auto pr-1">
          <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-2">
            {filteredOps.map((op) => {
              const checked = squad.includes(op.name);
              return (
                <button
                  key={op.char_id}
                  type="button"
                  onClick={() => toggleOp(op.name)}
                  className={`relative p-3 rounded-panel border text-left transition-colors overflow-hidden ${
                    checked
                      ? 'bg-accent-soft/60 border-accent-primary text-ink-primary'
                      : 'bg-surface-panel border-line-subtle hover:border-line-strong text-ink-secondary'
                  }`}
                >
                  {checked && <SelectedCornerBadge />}
                  <div className="text-sm font-semibold text-ink-primary truncate pr-5">
                    {op.name}
                  </div>
                  <div className="font-mono text-[11px] text-ink-muted mt-1">
                    精{op.elite} · Lv.{op.level}
                  </div>
                </button>
              );
            })}
          </div>
        </div>
      </section>

      {/* 右栏：编队摘要与候选池抽屉 */}
      <aside className="w-[340px] shrink-0 bg-surface-panel/95 border border-line-strong rounded-panel flex flex-col min-h-0 overflow-hidden">
        <div className="h-[2.5px] w-full bg-accent-primary shrink-0" />
        <div className="p-5 flex-1 flex flex-col min-h-0 space-y-4 overflow-y-auto">
          <div>
            <div className="font-mono text-[10px] tracking-[0.2em] text-accent-primary">
              SQUAD CONFIG
            </div>
            <h3 className="text-lg font-bold text-ink-primary mt-0.5">编队与候选池</h3>
          </div>

          <div className="space-y-2">
            <div className="text-xs text-ink-muted">选人模式</div>
            <div className="grid grid-cols-2 gap-2">
              <button
                type="button"
                onClick={() => setSquadMode('auto')}
                className={`py-2 px-2.5 rounded-control text-xs border transition-colors ${
                  squadMode === 'auto'
                    ? 'bg-accent-soft border-accent-primary text-accent-primary font-semibold'
                    : 'bg-surface-inset border-line-subtle text-ink-secondary'
                }`}
              >
                允许补充 (auto)
              </button>
              <button
                type="button"
                onClick={() => setSquadMode('only')}
                className={`py-2 px-2.5 rounded-control text-xs border transition-colors ${
                  squadMode === 'only'
                    ? 'bg-accent-soft border-accent-primary text-accent-primary font-semibold'
                    : 'bg-surface-inset border-line-subtle text-ink-secondary'
                }`}
              >
                仅用已选 (only)
              </button>
            </div>
          </div>

          <div className="space-y-1.5">
            <label className="text-xs text-ink-muted">助战干员（可选）</label>
            <Input
              value={support}
              onChange={(e) => setSupport(e.target.value)}
              placeholder="如 维什戴尔"
            />
          </div>

          <Card className="bg-surface-inset space-y-2">
            <div className="flex items-center justify-between">
              <span className="text-xs text-ink-muted">已勾选干员</span>
              <div className="flex items-center gap-2">
                <Badge tone="accent">{squad.length} 人</Badge>
                {squad.length > 0 && (
                  <button
                    type="button"
                    onClick={() => setSquad([])}
                    className="text-[11px] text-ink-muted hover:text-status-danger inline-flex items-center gap-0.5"
                  >
                    <Trash2 className="w-3 h-3" />
                    清空
                  </button>
                )}
              </div>
            </div>
            {squad.length > 0 ? (
              <div className="flex flex-wrap gap-1.5">
                {squad.map((name) => (
                  <button
                    key={name}
                    type="button"
                    onClick={() => toggleOp(name)}
                    className="px-2 py-0.5 rounded-control bg-surface-elevated border border-line-subtle text-xs text-ink-primary hover:border-status-danger"
                  >
                    {name} ×
                  </button>
                ))}
              </div>
            ) : (
              <p className="text-xs text-ink-muted">未手动勾选，将按练度自动选人。</p>
            )}
            {poolPreview && (
              <p className="text-[11px] text-ink-secondary border-t border-line-subtle pt-2">
                {poolPreview.note}
              </p>
            )}
          </Card>

          <div className="mt-auto pt-3 border-t border-line-subtle">
            <TacticalActionButton
              eyebrow="NEXT STEP // 03"
              title="进入战术推演"
              onClick={() => setActiveTab('solver')}
            />
          </div>
        </div>
      </aside>
    </div>
  );
};
