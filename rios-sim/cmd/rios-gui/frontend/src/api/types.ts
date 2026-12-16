// 与 Go 后端 rios-sim/app/* 及 cmd/rios-gui/api_*.go 严格对齐的 TypeScript 契约

export interface CheckItem {
  name: string;
  ok: boolean;
  fatal: boolean;
  blocks: boolean;
  detail: string;
  fix?: string;
}

export interface SetupStep {
  key: 'python' | 'data' | 'derived' | string;
  what: string;
  why: string;
}

export interface LogEvent {
  step: string;
  stream: 'stdout' | 'stderr' | 'progress' | string;
  line: string;
  phase?: 'download' | 'rebuild' | string;
  stage_key?: string;
  state?: 'run' | 'tick' | 'ok' | 'skip' | 'fail' | string;
  done?: number;
  total?: number;
  bytes?: number;
  speed_bps?: number;
}

export interface UpdateInfo {
  checked: boolean;
  note: string;
  data_update: boolean;
  data_local: string;
  data_remote: string;
  pack_local: string;
  pack_latest: string;
  pack_update: boolean;
  actions?: string[];
}

export interface ChapterPartDTO {
  zone_id: string;
  title: string;
  levels: number;
}

export interface ChapterDTO {
  key: string;
  title: string;
  subtitle: string;
  levels: number;
  sort_type: string;
  parts: ChapterPartDTO[];
}

export interface CatalogSummary {
  total_stages: number;
  chapters: ChapterDTO[];
}

export interface ZoneEnvDTO {
  env: string;
  label: string;
  levels: number;
}

export interface EnvsResponse {
  shown: boolean;
  envs: ZoneEnvDTO[];
}

export interface StageDTO {
  level_id: string;
  code: string;
  name: string;
  difficulty: string;
  zone_id: string;
  diff_group: string;
  hard_level_id?: string;
  packed: boolean;
}

export interface LoadOptions {
  character_limit: number;
  max_life_point: number;
  initial_cost: number;
  max_cost: number;
}

export interface StageEnsureResult {
  level_id: string;
  packed: boolean;
  fetched: boolean;
  bytes: number;
}

export interface StagePreparation {
  ensure: StageEnsureResult;
  options: LoadOptions;
  ensure_error?: string;
  load_error?: string;
}

export interface RosterOperator {
  char_id: string;
  name: string;
  profession: string;
  sub_profession: string;
  elite: number;
  level: number;
}

export interface RosterData {
  source: string;
  complete: boolean;
  note: string;
  count: number;
  operators: RosterOperator[];
  path: string;
}

export interface PingInfo {
  proto: number;
  python: string;
  uid: string;
  cred_state: 'cred' | 'hgtoken' | 'none' | string;
}

export interface AccountRow {
  uid: string;
  game_uid: string;
  nick: string;
  known: boolean;
  current: boolean;
  line: string;
}

export interface AccountsInfo {
  current: string;
  game_uid: string;
  accounts: AccountRow[];
}

export interface FillResult {
  total: number;
  todo: number;
  filled: number;
  skipped: number;
  lines: string[];
}

export interface QRStartInfo {
  phase: string;
  url: string;
  qr_matrix: string[];
  qr_size: number;
  qr_note: string;
  text: string;
}

export interface QRPollInfo {
  phase: string;
  status: number | null;
  text: string;
  url: string;
}

export interface PoolPreview {
  pool: string[];
  note: string;
}

export interface MechanismGap {
  id: string;
  status: string;
  source: string;
  operator?: string;
  char_id?: string;
  source_id?: string;
  source_name?: string;
  instance: number;
  slot?: number;
  level?: number;
  key: string;
  reason: string;
  description?: string;
}

export interface SolveStepView {
  depth: number;
  tried: number;
  kept: number;
  stars: number;
  line: string;
  who: string[];
  states: number;
}

export interface SolveOutView {
  status: string;
  placeholders?: MechanismGap[];
  ok: boolean;
  plan?: unknown;
  verdict?: unknown;
  stars: number;
  steps?: SolveStepView[];
  depth: number;
  evaluated: number;
  note: string;
  support: string;
}

export interface ProgressSnapshot {
  request_id: number;
  phase: string;
  depth: number;
  max_depth: number;
  evaluated: number;
  completed: number;
  total: number;
  candidates: number;
  kept: number;
  best_stars: number;
  best_line: string;
  elapsed_seconds: number;
  message: string;
}

export interface SolveEvent {
  task_id: number;
  kind: 'round_start' | 'progress' | 'round_done' | 'finished' | 'error' | string;
  round: number;
  depth: number;
  snapshot?: ProgressSnapshot;
  result?: SolveOutView;
  error?: string;
}

export interface SolveStartRequest {
  level_id: string;
  roster_path: string;
  difficulty: string;
  pool: string[];
  per_op: number;
  beam: number;
  support?: string;
  deploy_limit?: number;
  ladder?: number[];
}

export interface VerdictView {
  won: boolean;
  elapsed: number;
  kills: number;
  leaks: number;
  life: number;
  damage_dealt: number;
}

export interface UsedOperator {
  name: string;
  skill?: number;
  skill_usage?: number;
  elite?: number;
  level?: number;
  mastery?: number;
  module?: string;
  [key: string]: unknown;
}

export interface ResultInspection {
  verdict?: VerdictView;
  stars: number;
  blocked: boolean;
  gaps?: MechanismGap[];
  gaps_text?: string;
  operators?: UsedOperator[];
  brief?: string;
}

export interface ExportRequest {
  level_id: string;
  stage_code: string;
  difficulty: string;
  roster_path: string;
  guides_dir: string;
  squad_names: string[];
  support?: string;
  status: string;
  placeholders?: MechanismGap[];
  plan: unknown;
  verdict: unknown;
}

export interface ExportResult {
  output_path: string;
  operators: UsedOperator[];
  brief: string;
  stars: number;
}

export interface RiosAPI {
  isDesktopRuntime: () => boolean;
  workspace: {
    getConfigPath: () => Promise<string>;
    getGuidesDir: () => Promise<string>;
    setGuidesDir: (path: string) => Promise<string>;
    browseGuidesDir: () => Promise<string>;
  };
  bootstrap: {
    preflight: () => Promise<CheckItem[]>;
    setupPlan: () => Promise<SetupStep[]>;
    checkUpdates: () => Promise<UpdateInfo>;
    browseDatapackFile: () => Promise<string>;
    runRebuildData: () => Promise<void>;
    installDatapack: (packPath: string) => Promise<void>;
    fetchLatestDatapack: () => Promise<void>;
    onLog: (handler: (ev: LogEvent) => void) => () => void;
  };
  catalog: {
    loadCatalog: (forceRefresh?: boolean) => Promise<CatalogSummary>;
    listEnvs: (zoneID: string) => Promise<EnvsResponse>;
    listStages: (zoneID: string, env: string, keyword: string) => Promise<StageDTO[]>;
    prepareStage: (levelID: string) => Promise<StagePreparation>;
  };
  account: {
    ping: () => Promise<PingInfo>;
    listAccounts: () => Promise<AccountsInfo>;
    activate: (uid: string) => Promise<void>;
    logout: () => Promise<void>;
    fillAccounts: () => Promise<FillResult>;
    fetchRoster: () => Promise<RosterData>;
    startQRLogin: () => Promise<QRStartInfo>;
    pollQRLogin: () => Promise<QRPollInfo>;
    cancelQRLogin: () => Promise<void>;
  };
  solver: {
    previewPool: (squad: string[], mode: string, roster: RosterData | null) => Promise<PoolPreview>;
    depthLadder: (deployLimit: number) => Promise<number[]>;
    startSolve: (req: SolveStartRequest) => Promise<number>;
    cancelSolve: () => Promise<boolean>;
    inspectResult: (
      planRaw: string,
      rosterPath: string,
      status: string,
      placeholders: MechanismGap[],
      verdictRaw: string
    ) => Promise<ResultInspection>;
    exportMAA: (req: ExportRequest) => Promise<ExportResult>;
    onEvent: (handler: (ev: SolveEvent) => void) => () => void;
  };
}
