import type {
  AccountRow,
  AccountsInfo,
  CatalogSummary,
  CheckItem,
  EnvsResponse,
  ExportRequest,
  ExportResult,
  FillResult,
  LogEvent,
  MechanismGap,
  PingInfo,
  PoolPreview,
  QRPollInfo,
  QRStartInfo,
  ResultInspection,
  RiosAPI,
  RosterData,
  SetupStep,
  SolveEvent,
  SolveStartRequest,
  StageDTO,
  StagePreparation,
  UpdateInfo,
} from './types';

declare global {
  interface Window {
    go?: {
      main?: {
        WorkspaceAPI?: {
          GetConfigPath: () => Promise<string>;
          GetGuidesDir: () => Promise<string>;
          SetGuidesDir: (path: string) => Promise<string>;
          BrowseGuidesDir: () => Promise<string>;
        };
        BootstrapAPI?: {
          Preflight: () => Promise<CheckItem[]>;
          SetupPlan: () => Promise<SetupStep[]>;
          CheckUpdates: () => Promise<UpdateInfo>;
          BrowseDatapackFile: () => Promise<string>;
          RunRebuildData: () => Promise<void>;
          InstallDatapack: (packPath: string) => Promise<void>;
          FetchLatestDatapack: () => Promise<void>;
        };
        CatalogAPI?: {
          LoadCatalog: (forceRefresh: boolean) => Promise<CatalogSummary>;
          ListEnvs: (zoneID: string) => Promise<EnvsResponse>;
          ListStages: (zoneID: string, env: string, keyword: string) => Promise<StageDTO[]>;
          PrepareStage: (levelID: string) => Promise<StagePreparation>;
        };
        AccountAPI?: {
          Ping: () => Promise<PingInfo>;
          ListAccounts: () => Promise<AccountsInfo>;
          Activate: (uid: string) => Promise<void>;
          Logout: () => Promise<void>;
          FillAccounts: () => Promise<FillResult>;
          FetchRoster: () => Promise<RosterData>;
          StartQRLogin: () => Promise<QRStartInfo>;
          PollQRLogin: () => Promise<QRPollInfo>;
          CancelQRLogin: () => Promise<void>;
        };
        SolverAPI?: {
          PreviewPool: (squad: string[], mode: string, roster: RosterData | null) => Promise<PoolPreview>;
          DepthLadder: (deployLimit: number) => Promise<number[]>;
          StartSolve: (req: SolveStartRequest) => Promise<number>;
          CancelSolve: () => Promise<boolean>;
          InspectResult: (
            planRaw: string,
            rosterPath: string,
            status: string,
            placeholders: MechanismGap[],
            verdictRaw: string
          ) => Promise<ResultInspection>;
          ExportMAA: (req: ExportRequest) => Promise<ExportResult>;
        };
      };
    };
    runtime?: {
      EventsOn: (eventName: string, callback: (...data: unknown[]) => void) => () => void;
    };
  }
}

function requireBinding<T>(binding: T | undefined, name: string): T {
  if (!binding) {
    throw new Error(`未检测到 Wails 桌面宿主绑定（${name}），请通过 rios-gui 桌面端运行。`);
  }
  return binding;
}

export const wailsClient: RiosAPI = {
  isDesktopRuntime: () => Boolean(window.go?.main),

  workspace: {
    getConfigPath: () => requireBinding(window.go?.main?.WorkspaceAPI, 'WorkspaceAPI').GetConfigPath(),
    getGuidesDir: () => requireBinding(window.go?.main?.WorkspaceAPI, 'WorkspaceAPI').GetGuidesDir(),
    setGuidesDir: (path) => requireBinding(window.go?.main?.WorkspaceAPI, 'WorkspaceAPI').SetGuidesDir(path),
    browseGuidesDir: () => requireBinding(window.go?.main?.WorkspaceAPI, 'WorkspaceAPI').BrowseGuidesDir(),
  },

  bootstrap: {
    preflight: () => requireBinding(window.go?.main?.BootstrapAPI, 'BootstrapAPI').Preflight(),
    setupPlan: () => requireBinding(window.go?.main?.BootstrapAPI, 'BootstrapAPI').SetupPlan(),
    checkUpdates: () => requireBinding(window.go?.main?.BootstrapAPI, 'BootstrapAPI').CheckUpdates(),
    browseDatapackFile: () => requireBinding(window.go?.main?.BootstrapAPI, 'BootstrapAPI').BrowseDatapackFile(),
    runRebuildData: () => requireBinding(window.go?.main?.BootstrapAPI, 'BootstrapAPI').RunRebuildData(),
    installDatapack: (packPath) => requireBinding(window.go?.main?.BootstrapAPI, 'BootstrapAPI').InstallDatapack(packPath),
    fetchLatestDatapack: () => requireBinding(window.go?.main?.BootstrapAPI, 'BootstrapAPI').FetchLatestDatapack(),
    onLog: (handler) => {
      if (!window.runtime?.EventsOn) {
        return () => {};
      }
      return window.runtime.EventsOn('bootstrap:log', (payload) => {
        if (payload && typeof payload === 'object') {
          handler(payload as LogEvent);
        }
      });
    },
  },

  catalog: {
    loadCatalog: (forceRefresh = false) =>
      requireBinding(window.go?.main?.CatalogAPI, 'CatalogAPI').LoadCatalog(forceRefresh),
    listEnvs: (zoneID) => requireBinding(window.go?.main?.CatalogAPI, 'CatalogAPI').ListEnvs(zoneID),
    listStages: (zoneID, env, keyword) =>
      requireBinding(window.go?.main?.CatalogAPI, 'CatalogAPI').ListStages(zoneID, env, keyword),
    prepareStage: (levelID) => requireBinding(window.go?.main?.CatalogAPI, 'CatalogAPI').PrepareStage(levelID),
  },

  account: {
    ping: () => requireBinding(window.go?.main?.AccountAPI, 'AccountAPI').Ping(),
    listAccounts: async () => {
      const res = await requireBinding(window.go?.main?.AccountAPI, 'AccountAPI').ListAccounts();
      return { ...res, accounts: (res.accounts ?? []) as AccountRow[] };
    },
    activate: (uid) => requireBinding(window.go?.main?.AccountAPI, 'AccountAPI').Activate(uid),
    logout: () => requireBinding(window.go?.main?.AccountAPI, 'AccountAPI').Logout(),
    fillAccounts: () => requireBinding(window.go?.main?.AccountAPI, 'AccountAPI').FillAccounts(),
    fetchRoster: () => requireBinding(window.go?.main?.AccountAPI, 'AccountAPI').FetchRoster(),
    startQRLogin: () => requireBinding(window.go?.main?.AccountAPI, 'AccountAPI').StartQRLogin(),
    pollQRLogin: () => requireBinding(window.go?.main?.AccountAPI, 'AccountAPI').PollQRLogin(),
    cancelQRLogin: () => requireBinding(window.go?.main?.AccountAPI, 'AccountAPI').CancelQRLogin(),
  },

  solver: {
    previewPool: (squad, mode, roster) =>
      requireBinding(window.go?.main?.SolverAPI, 'SolverAPI').PreviewPool(squad, mode, roster),
    depthLadder: (deployLimit) => requireBinding(window.go?.main?.SolverAPI, 'SolverAPI').DepthLadder(deployLimit),
    startSolve: (req) => requireBinding(window.go?.main?.SolverAPI, 'SolverAPI').StartSolve(req),
    cancelSolve: () => requireBinding(window.go?.main?.SolverAPI, 'SolverAPI').CancelSolve(),
    inspectResult: (planRaw, rosterPath, status, placeholders, verdictRaw) =>
      requireBinding(window.go?.main?.SolverAPI, 'SolverAPI').InspectResult(
        planRaw,
        rosterPath,
        status,
        placeholders,
        verdictRaw
      ),
    exportMAA: (req) => requireBinding(window.go?.main?.SolverAPI, 'SolverAPI').ExportMAA(req),
    onEvent: (handler) => {
      if (!window.runtime?.EventsOn) {
        return () => {};
      }
      return window.runtime.EventsOn('solver:event', (payload) => {
        if (payload && typeof payload === 'object') {
          handler(payload as SolveEvent);
        }
      });
    },
  },
};
