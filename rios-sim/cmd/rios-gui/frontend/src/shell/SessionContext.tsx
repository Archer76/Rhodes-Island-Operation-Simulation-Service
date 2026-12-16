import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import {
  api,
  type AccountsInfo,
  type CheckItem,
  type PingInfo,
  type RosterData,
  type SolveOutView,
  type StageDTO,
  type StagePreparation,
} from '../api';

export type NavTab = 'stages' | 'squad' | 'solver' | 'result' | 'bootstrap' | 'account';
export type SquadMode = 'auto' | 'only';

export interface SessionState {
  activeTab: NavTab;
  setActiveTab: (tab: NavTab) => void;

  selectedStage: StageDTO | null;
  setSelectedStage: (stage: StageDTO | null) => void;

  stagePrep: StagePreparation | null;
  setStagePrep: (prep: StagePreparation | null) => void;

  checks: CheckItem[];
  refreshPreflight: () => Promise<void>;

  ping: PingInfo | null;
  accounts: AccountsInfo | null;
  refreshAccount: () => Promise<void>;

  roster: RosterData | null;
  setRoster: (roster: RosterData | null) => void;
  syncingRoster: boolean;
  syncRoster: () => Promise<void>;

  squad: string[];
  setSquad: React.Dispatch<React.SetStateAction<string[]>>;

  squadMode: SquadMode;
  setSquadMode: (mode: SquadMode) => void;

  support: string;
  setSupport: (name: string) => void;

  solveResult: SolveOutView | null;
  setSolveResult: (res: SolveOutView | null) => void;
}

const SessionContext = createContext<SessionState | null>(null);

export const SessionProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  // 启动直达 01 关卡目录工作台
  const [activeTab, setActiveTab] = useState<NavTab>('stages');
  const [selectedStage, setSelectedStage] = useState<StageDTO | null>(null);
  const [stagePrep, setStagePrep] = useState<StagePreparation | null>(null);

  const [checks, setChecks] = useState<CheckItem[]>([]);
  const [ping, setPing] = useState<PingInfo | null>(null);
  const [accounts, setAccounts] = useState<AccountsInfo | null>(null);

  const [roster, setRoster] = useState<RosterData | null>(null);
  const [syncingRoster, setSyncingRoster] = useState(false);

  const [squad, setSquad] = useState<string[]>([]);
  const [squadMode, setSquadMode] = useState<SquadMode>('auto');
  const [support, setSupport] = useState<string>('');
  const [solveResult, setSolveResult] = useState<SolveOutView | null>(null);

  const refreshPreflight = useCallback(async () => {
    try {
      const items = await api.bootstrap.preflight();
      setChecks(items ?? []);
    } catch {
      // ignore in non-desktop preview
    }
  }, []);

  const syncRoster = useCallback(async () => {
    setSyncingRoster(true);
    try {
      const data = await api.account.fetchRoster();
      setRoster(data);
    } catch {
      // keep existing roster state
    } finally {
      setSyncingRoster(false);
    }
  }, []);

  const refreshAccount = useCallback(async () => {
    try {
      const [p, initialAcc] = await Promise.all([api.account.ping(), api.account.listAccounts()]);
      let acc = initialAcc;
      const curRow =
        acc?.accounts?.find((r) => r.current) ??
        acc?.accounts?.find((r) => r.uid === acc?.current);
      // 若已登录但本机账号表尚未缓存真实游戏昵称，自动联网补全一次
      if (p?.cred_state === 'cred' && (!curRow || !curRow.nick?.trim())) {
        try {
          await api.account.fillAccounts();
          acc = await api.account.listAccounts();
        } catch {
          // 补全失败时保留已有账号数据
        }
      }
      setPing(p);
      setAccounts(acc);
      if (p?.cred_state === 'cred') {
        setRoster((prev) => {
          if (!prev) {
            void api.account
              .fetchRoster()
              .then((r) => setRoster(r))
              .catch(() => {});
          }
          return prev;
        });
      }
    } catch {
      // ignore in non-desktop preview
    }
  }, []);

  useEffect(() => {
    void refreshPreflight();
    void refreshAccount();
  }, [refreshPreflight, refreshAccount]);

  const value = useMemo<SessionState>(
    () => ({
      activeTab,
      setActiveTab,
      selectedStage,
      setSelectedStage,
      stagePrep,
      setStagePrep,
      checks,
      refreshPreflight,
      ping,
      accounts,
      refreshAccount,
      roster,
      setRoster,
      syncingRoster,
      syncRoster,
      squad,
      setSquad,
      squadMode,
      setSquadMode,
      support,
      setSupport,
      solveResult,
      setSolveResult,
    }),
    [
      activeTab,
      selectedStage,
      stagePrep,
      checks,
      refreshPreflight,
      ping,
      accounts,
      refreshAccount,
      roster,
      syncingRoster,
      syncRoster,
      squad,
      squadMode,
      support,
      solveResult,
    ]
  );

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
};

export function useSession(): SessionState {
  const ctx = useContext(SessionContext);
  if (!ctx) {
    throw new Error('useSession must be used inside SessionProvider');
  }
  return ctx;
}
