import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { RefreshCw, Search } from 'lucide-react';
import {
  api,
  type ChapterDTO,
  type ChapterPartDTO,
  type StageDTO,
  type ZoneEnvDTO,
} from '../../api';
import {
  Badge,
  Button,
  EmptyState,
  Input,
  SelectedCornerBadge,
  TacticalActionButton,
} from '../../components';
import { useSession } from '../../shell/SessionContext';

type ChapterCategory = 'ALL' | 'MAIN' | 'ACTIVITY' | 'CAMPAIGN';
type TileSize = 'sm' | 'md' | 'lg';

interface StageGroup {
  key: string;
  code: string;
  name: string;
  zoneId: string;
  packed: boolean;
  variants: StageDTO[];
}

const DIFF_LABELS: Record<string, string> = {
  NORMAL: '普通作战',
  FOUR_STAR: '突袭作战',
  SIX_STAR: '险地作战',
  RUNE: '危机合约',
};

const DIFF_SHORT: Record<string, string> = {
  NORMAL: '普通',
  FOUR_STAR: '突袭',
  SIX_STAR: '险地',
  RUNE: '合约',
};

const DIFF_RANK: Record<string, number> = {
  NORMAL: 0,
  FOUR_STAR: 1,
  SIX_STAR: 2,
  RUNE: 3,
};

function difficultyLabel(diff: string): string {
  return DIFF_LABELS[diff] || diff || '普通作战';
}

function difficultyShort(diff: string): string {
  return DIFF_SHORT[diff] || diff || '普通';
}

function matchesCategory(ch: ChapterDTO, cat: ChapterCategory): boolean {
  if (cat === 'ALL') return true;
  if (cat === 'MAIN') return ch.sort_type === 'MAINLINE' || ch.sort_type === 'MAINLINE_ACTIVITY';
  if (cat === 'ACTIVITY') return ch.sort_type === 'ACTIVITY' || ch.sort_type === 'BRANCHLINE';
  if (cat === 'CAMPAIGN') return ch.sort_type === 'CAMPAIGN';
  return true;
}

function groupStagesByCode(rows: StageDTO[], isCampaign: boolean): StageGroup[] {
  const map = new Map<string, StageGroup>();
  const order: StageGroup[] = [];

  for (const row of rows) {
    // 剿灭作战同一国家下多关共用国名 code，按 level_id 独立成卡；其余按 code+name+diff_group 归并不同难度
    const key = isCampaign
      ? row.level_id
      : `${row.zone_id}::${row.code || row.level_id}::${row.name}::${row.diff_group || ''}`;
    let g = map.get(key);
    if (!g) {
      g = {
        key,
        code: row.code || row.level_id,
        name: row.name,
        zoneId: row.zone_id,
        packed: row.packed,
        variants: [],
      };
      map.set(key, g);
      order.push(g);
    }
    if (row.packed) g.packed = true;
    g.variants.push(row);
  }

  for (const g of order) {
    g.variants.sort(
      (a, b) => (DIFF_RANK[a.difficulty] ?? 9) - (DIFF_RANK[b.difficulty] ?? 9)
    );
  }
  return order;
}

export const StagesPage: React.FC = () => {
  const {
    selectedStage,
    setSelectedStage,
    stagePrep,
    setStagePrep,
    setSquadMode,
    setActiveTab,
  } = useSession();

  const [chapters, setChapters] = useState<ChapterDTO[]>([]);
  const [category, setCategory] = useState<ChapterCategory>('ALL');
  const [selectedChapter, setSelectedChapter] = useState<ChapterDTO | null>(null);
  const [selectedPart, setSelectedPart] = useState<ChapterPartDTO | null>(null);
  const [envs, setEnvs] = useState<ZoneEnvDTO[]>([]);
  const [envsShown, setEnvsShown] = useState(false);
  const [selectedEnv, setSelectedEnv] = useState<string>('');
  const [stages, setStages] = useState<StageDTO[]>([]);
  const [keyword, setKeyword] = useState('');
  const [tileSize, setTileSize] = useState<TileSize>('md');
  const [loading, setLoading] = useState(false);
  const [preparing, setPreparing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadCatalog = useCallback(async (force = false) => {
    setLoading(true);
    setError(null);
    try {
      const summary = await api.catalog.loadCatalog(force);
      const list = summary.chapters ?? [];
      setChapters(list);
      if (list.length > 0) {
        setSelectedChapter((prev) => {
          const next = prev && list.some((c) => c.key === prev.key) ? prev : list[0];
          if (next.parts?.length) {
            setSelectedPart((p) => (p && next.parts.some((x) => x.zone_id === p.zone_id) ? p : next.parts[0]));
          }
          return next;
        });
      }
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadCatalog(false);
  }, [loadCatalog]);

  const filteredChapters = useMemo(
    () => chapters.filter((ch) => matchesCategory(ch, category)),
    [chapters, category]
  );

  useEffect(() => {
    if (!selectedPart) {
      setEnvs([]);
      setEnvsShown(false);
      setSelectedEnv('');
      return;
    }
    let cancelled = false;
    api.catalog
      .listEnvs(selectedPart.zone_id)
      .then((res) => {
        if (cancelled) return;
        setEnvs(res.envs ?? []);
        setEnvsShown(res.shown);
        setSelectedEnv(res.shown && res.envs?.length ? res.envs[0].env : '');
      })
      .catch((e) => {
        if (!cancelled) setError(String(e));
      });
    return () => {
      cancelled = true;
    };
  }, [selectedPart]);

  useEffect(() => {
    const trimmed = keyword.trim();
    if (!selectedPart && !trimmed) {
      setStages([]);
      return;
    }
    let cancelled = false;
    const zoneId = trimmed ? '' : selectedPart?.zone_id ?? '';
    const env = trimmed ? '' : selectedEnv;
    api.catalog
      .listStages(zoneId, env, trimmed)
      .then((rows) => {
        if (!cancelled) setStages(rows ?? []);
      })
      .catch((e) => {
        if (!cancelled) setError(String(e));
      });
    return () => {
      cancelled = true;
    };
  }, [selectedPart, selectedEnv, keyword]);

  const isCampaignView = !keyword.trim() && selectedChapter?.sort_type === 'CAMPAIGN';
  const stageGroups = useMemo(
    () => groupStagesByCode(stages, isCampaignView),
    [stages, isCampaignView]
  );

  const activeGroup = useMemo(() => {
    if (!selectedStage) return null;
    return (
      stageGroups.find((g) => g.variants.some((v) => v.level_id === selectedStage.level_id)) ??
      null
    );
  }, [stageGroups, selectedStage]);

  const selectStageVariant = useCallback(
    async (st: StageDTO) => {
      setSelectedStage(st);
      setPreparing(true);
      setError(null);
      try {
        const prep = await api.catalog.prepareStage(st.level_id);
        setStagePrep(prep);
      } catch (e) {
        setError(String(e));
      } finally {
        setPreparing(false);
      }
    },
    [setSelectedStage, setStagePrep]
  );

  const gridColsClass =
    tileSize === 'sm'
      ? 'grid-cols-3 gap-2'
      : tileSize === 'lg'
      ? 'grid-cols-1 gap-2.5'
      : 'grid-cols-2 gap-2.5';

  return (
    <div className="h-full flex gap-4 min-h-0">
      {/* 左栏：章节类别 + 搜索框 + 按发布顺序排列的章节列表（无冗余数量） */}
      <aside className="w-[276px] shrink-0 bg-surface-panel border border-line-subtle rounded-panel flex flex-col min-h-0">
        <div className="p-3.5 border-b border-line-subtle space-y-2.5">
          <div>
            <div className="font-mono text-[9.5px] tracking-[0.2em] text-accent-primary">
              CHAPTER INDEX
            </div>
            <h2 className="text-base font-display font-bold text-ink-primary mt-0.5">章节与活动</h2>
          </div>

          {/* 分类胶囊 */}
          <div className="grid grid-cols-4 gap-1.5">
            {(
              [
                ['ALL', '全部'],
                ['MAIN', '主线'],
                ['ACTIVITY', '活动'],
                ['CAMPAIGN', '剿灭'],
              ] as const
            ).map(([key, label]) => {
              const active = category === key;
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() => {
                    setCategory(key);
                    setKeyword('');
                  }}
                  className={`py-1 rounded-full text-[11px] border transition-colors ${
                    active
                      ? 'bg-accent-soft border-accent-primary text-accent-primary font-semibold'
                      : 'bg-surface-elevated border-line-subtle text-ink-secondary hover:text-ink-primary'
                  }`}
                >
                  {label}
                </button>
              );
            })}
          </div>

          {/* 搜索框位于分类胶囊下方 */}
          <div className="relative">
            <Search className="w-3.5 h-3.5 text-ink-muted absolute left-2.5 top-1/2 -translate-y-1/2" />
            <Input
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="搜索关卡代号 / 名称..."
              className="pl-8 text-xs py-1.5"
            />
          </div>
        </div>

        {/* 按发布顺序排列的章节列表 */}
        <div className="flex-1 overflow-y-auto p-2 space-y-1">
          {filteredChapters.map((ch) => {
            const active = selectedChapter?.key === ch.key && !keyword.trim();
            return (
              <button
                key={ch.key}
                type="button"
                onClick={() => {
                  setKeyword('');
                  setSelectedChapter(ch);
                  setSelectedPart(ch.parts?.[0] ?? null);
                }}
                className={`relative w-full text-left px-3 py-2.5 rounded-control border transition-colors ${
                  active
                    ? 'bg-surface-elevated border-accent-primary/45 text-ink-primary'
                    : 'bg-transparent border-transparent hover:bg-surface-elevated/60 text-ink-secondary'
                }`}
              >
                {active && (
                  <span className="absolute left-0 top-0 bottom-0 w-[3px] bg-accent-primary rounded-l-control" />
                )}
                <div className="text-[13px] font-semibold truncate">{ch.title}</div>
                {ch.subtitle && (
                  <div className="text-[11px] text-ink-muted truncate mt-0.5">{ch.subtitle}</div>
                )}
              </button>
            );
          })}
        </div>
      </aside>

      {/* 中栏：全区域用于关卡磁贴 + 顶栏环境分层与磁贴大小调节 */}
      <section className="flex-1 min-w-0 flex flex-col gap-3 min-h-0">
        {/* 紧凑工具条 */}
        <div className="shrink-0 bg-surface-panel border border-line-subtle rounded-panel px-3.5 py-2 flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-1.5 min-w-0">
            {!keyword.trim() && selectedChapter && selectedChapter.parts.length > 1 && (
              <>
                {selectedChapter.parts.map((part) => (
                  <button
                    key={part.zone_id}
                    type="button"
                    onClick={() => setSelectedPart(part)}
                    className={`px-2.5 py-1 rounded-control text-xs border transition-colors ${
                      selectedPart?.zone_id === part.zone_id
                        ? 'bg-accent-soft border-accent-primary text-accent-primary font-medium'
                        : 'bg-surface-elevated border-line-subtle text-ink-secondary hover:text-ink-primary'
                    }`}
                  >
                    {part.title || part.zone_id}
                  </button>
                ))}
              </>
            )}

            {!keyword.trim() && envsShown && envs.length > 1 && (
              <div className="flex items-center gap-1.5">
                <span className="font-mono text-[10px] text-ink-muted tracking-wider">ENV</span>
                {envs.map((e) => (
                  <button
                    key={e.env}
                    type="button"
                    onClick={() => setSelectedEnv(e.env)}
                    className={`px-2.5 py-1 rounded-full text-[11px] border transition-colors ${
                      selectedEnv === e.env
                        ? 'bg-accent-soft border-accent-primary text-accent-primary font-semibold'
                        : 'bg-surface-elevated border-line-subtle text-ink-secondary hover:text-ink-primary'
                    }`}
                  >
                    {e.label || e.env}
                  </button>
                ))}
              </div>
            )}

            {keyword.trim() && (
              <span className="text-xs text-ink-secondary">
                全局检索：<span className="font-mono text-accent-primary">{keyword.trim()}</span>
              </span>
            )}
          </div>

          {/* 磁贴大小调节（小 / 中 / 大）+ 刷新 */}
          <div className="flex items-center gap-2 shrink-0">
            <span className="text-[11px] text-ink-muted">磁贴</span>
            <div className="inline-flex bg-surface-inset border border-line-subtle rounded-control p-0.5">
              {(
                [
                  ['sm', '小'],
                  ['md', '中'],
                  ['lg', '大'],
                ] as const
              ).map(([size, label]) => (
                <button
                  key={size}
                  type="button"
                  onClick={() => setTileSize(size)}
                  className={`px-2.5 py-0.5 text-[11px] rounded-control transition-colors ${
                    tileSize === size
                      ? 'bg-accent-soft text-accent-primary font-semibold'
                      : 'text-ink-muted hover:text-ink-primary'
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
            <Button size="sm" onClick={() => void loadCatalog(true)} disabled={loading}>
              <RefreshCw className={`w-3 h-3 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
          </div>
        </div>

        {error && (
          <div className="shrink-0 bg-status-danger-soft border border-status-danger rounded-panel px-3.5 py-2 text-xs text-status-danger">
            {error}
          </div>
        )}

        {/* 全空间关卡磁贴网格 */}
        <div className="flex-1 overflow-y-auto pr-1">
          {stageGroups.length === 0 ? (
            <EmptyState title="暂无匹配关卡" description="请切换左侧章节分类或调整搜索关键字。" />
          ) : (
            <div className={`grid ${gridColsClass}`}>
              {stageGroups.map((group) => {
                const isSelected = Boolean(
                  selectedStage && group.variants.some((v) => v.level_id === selectedStage.level_id)
                );
                const diffText = group.variants.map((v) => difficultyShort(v.difficulty)).join(' / ');
                return (
                  <button
                    key={group.key}
                    type="button"
                    onClick={() => void selectStageVariant(group.variants[0])}
                    className={`relative text-left rounded-panel border transition-colors overflow-hidden ${
                      tileSize === 'sm' ? 'p-2.5' : tileSize === 'lg' ? 'p-4' : 'p-3.5'
                    } ${
                      isSelected
                        ? 'bg-accent-soft/60 border-accent-primary text-ink-primary'
                        : 'bg-surface-panel border-line-subtle hover:border-line-strong text-ink-secondary'
                    }`}
                  >
                    {isSelected && <SelectedCornerBadge />}
                    <div className="flex items-baseline gap-2.5 pr-5">
                      {!isCampaignView && (
                        <span
                          className={`font-mono font-bold text-ink-primary shrink-0 ${
                            tileSize === 'sm' ? 'text-sm' : tileSize === 'lg' ? 'text-xl' : 'text-base'
                          }`}
                        >
                          {group.code}
                        </span>
                      )}
                      <span
                        className={`truncate ${
                          isCampaignView
                            ? tileSize === 'sm'
                              ? 'text-sm font-semibold text-ink-primary'
                              : tileSize === 'lg'
                              ? 'text-lg font-bold text-ink-primary'
                              : 'text-[15px] font-semibold text-ink-primary'
                            : `${tileSize === 'sm' ? 'text-xs' : 'text-sm'} ${
                                isSelected ? 'text-ink-primary font-semibold' : 'text-ink-secondary'
                              }`
                        }`}
                      >
                        {group.name || group.code}
                      </span>
                    </div>

                    <div className="flex items-center justify-between gap-2 mt-2">
                      <span className="font-mono text-[10.5px] text-ink-muted truncate">
                        {group.variants[0].level_id}
                      </span>
                      <div className="flex items-center gap-1.5 shrink-0">
                        {group.packed && <Badge tone="ok">离线包</Badge>}
                        <span
                          className={`text-[10.5px] ${
                            isSelected ? 'text-accent-primary font-semibold' : 'text-ink-muted'
                          }`}
                        >
                          {diffText}
                        </span>
                      </div>
                    </div>
                  </button>
                );
              })}
            </div>
          )}
        </div>
      </section>

      {/* 右栏：半透明磨砂详情抽屉 */}
      <aside className="w-[356px] shrink-0 bg-surface-panel/95 border border-line-strong rounded-panel flex flex-col min-h-0 overflow-hidden relative">
        <div className="h-[2.5px] w-full bg-accent-primary shrink-0" />

        {!selectedStage ? (
          <div className="flex-1 flex items-center justify-center p-6 text-center">
            <div className="space-y-1.5">
              <div className="font-mono text-[10px] tracking-[0.2em] text-accent-primary">
                STAGE BRIEFING
              </div>
              <p className="text-sm font-medium text-ink-primary">请从左侧选择目标关卡</p>
              <p className="text-xs text-ink-muted">选定后可在此切换作战难度并查看关卡参数。</p>
            </div>
          </div>
        ) : (
          <div className="flex-1 flex flex-col min-h-0 p-5 overflow-y-auto">
            {/* 头部信息 */}
            <div>
              <div className="flex items-center justify-between gap-2">
                <span className="font-mono text-[10px] tracking-[0.2em] text-accent-primary">
                  STAGE BRIEFING
                </span>
                {preparing && <Badge tone="info">装载中...</Badge>}
              </div>
              <div className="flex items-baseline gap-2.5 mt-1.5">
                <span className="font-mono text-3xl font-extrabold text-ink-primary leading-none">
                  {selectedStage.code}
                </span>
                <span className="text-lg font-bold text-ink-primary truncate">
                  {selectedStage.name}
                </span>
              </div>
              <div className="font-mono text-[11px] text-ink-muted mt-1">
                {selectedStage.level_id}
              </div>
            </div>

            {/* 同一关卡的不同难度选择（按游戏内叫法） */}
            <div className="mt-4">
              <div className="font-mono text-[10px] tracking-[0.16em] text-ink-muted mb-2">
                DIFFICULTY // 作战难度
              </div>
              <div className="grid grid-cols-2 gap-2">
                {(activeGroup?.variants ?? [selectedStage]).map((variant) => {
                  const active = variant.level_id === selectedStage.level_id;
                  return (
                    <button
                      key={variant.level_id}
                      type="button"
                      onClick={() => void selectStageVariant(variant)}
                      className={`py-2 px-3 rounded-control text-xs font-medium border transition-colors ${
                        active
                          ? 'bg-accent-soft border-accent-primary text-accent-primary font-semibold'
                          : 'bg-surface-inset border-line-subtle text-ink-secondary hover:border-line-strong hover:text-ink-primary'
                      }`}
                    >
                      {difficultyLabel(variant.difficulty)}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="my-4 border-t border-line-subtle" />

            {/* 2x2 核心参数大数字仪表盘 */}
            <div className="grid grid-cols-2 gap-2.5">
              <div className="bg-surface-inset border border-line-subtle rounded-control p-3">
                <div className="text-[11px] text-ink-muted">部署人数上限</div>
                <div className="font-mono text-2xl font-bold text-ink-primary mt-1">
                  {stagePrep?.options?.character_limit || '-'}
                </div>
                <div className="h-[2px] w-10 bg-accent-primary mt-2" />
              </div>

              <div className="bg-surface-inset border border-line-subtle rounded-control p-3">
                <div className="text-[11px] text-ink-muted">目标点生命</div>
                <div className="font-mono text-2xl font-bold text-ink-primary mt-1">
                  {stagePrep?.options?.max_life_point || '-'}
                </div>
                <div className="h-[2px] w-10 bg-status-ok mt-2" />
              </div>

              <div className="bg-surface-inset border border-line-subtle rounded-control p-3">
                <div className="text-[11px] text-ink-muted">初始部署费用</div>
                <div className="font-mono text-2xl font-bold text-ink-primary mt-1">
                  {stagePrep?.options?.initial_cost ?? '-'}
                </div>
                <div className="h-[2px] w-10 bg-status-warn mt-2" />
              </div>

              <div className="bg-surface-inset border border-line-subtle rounded-control p-3">
                <div className="text-[11px] text-ink-muted">费用上限</div>
                <div className="font-mono text-2xl font-bold text-ink-primary mt-1">
                  {stagePrep?.options?.max_cost || '-'}
                </div>
                <div className="h-[2px] w-10 bg-line-strong mt-2" />
              </div>
            </div>

            {/* 作战简报区（替代冗余技术读数，异常时才提示诊断） */}
            <div className="mt-4 flex-1 flex flex-col min-h-[108px]">
              <div className="font-mono text-[10px] tracking-[0.16em] text-ink-muted mb-2">
                DESCRIPTION // 作战简报
              </div>
              <div className="flex-1 bg-surface-inset border border-line-subtle rounded-control p-3 text-xs text-ink-secondary leading-relaxed space-y-2">
                {stagePrep?.ensure_error || stagePrep?.load_error ? (
                  <div className="text-status-danger space-y-1">
                    {stagePrep.ensure_error && <div>数据加载异常：{stagePrep.ensure_error}</div>}
                    {stagePrep.load_error && <div>引擎装载异常：{stagePrep.load_error}</div>}
                  </div>
                ) : (
                  <p className="text-ink-muted">
                    当前目标：{selectedStage.code} {selectedStage.name}（
                    {difficultyLabel(selectedStage.difficulty)}）。
                    {selectedStage.packed ? '本地离线活动包已就绪。' : '关卡参数已装载，可直接进入编队或推演。'}
                  </p>
                )}
              </div>
            </div>

            {/* 底部行动区：默认浅蓝+深蓝条，Hover 切亮白+浅蓝条 */}
            <div className="mt-4 pt-4 border-t border-line-subtle space-y-2.5">
              <TacticalActionButton
                eyebrow="NEXT STEP // 02"
                title="前往编队配置"
                onClick={() => setActiveTab('squad')}
              />
              <Button
                variant="secondary"
                className="w-full py-2.5 text-xs"
                onClick={() => {
                  setSquadMode('auto');
                  setActiveTab('solver');
                }}
              >
                按当前名册自动编队并直接推演
              </Button>
            </div>
          </div>
        )}
      </aside>
    </div>
  );
};
