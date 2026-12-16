import React from 'react';
import { AccountPage } from './features/account/AccountPage';
import { BootstrapPage } from './features/bootstrap/BootstrapPage';
import { ResultPage } from './features/result/ResultPage';
import { SolverPage } from './features/solver/SolverPage';
import { SquadPage } from './features/squad/SquadPage';
import { StagesPage } from './features/stages/StagesPage';
import { AppShell } from './shell/AppShell';
import { SessionProvider, useSession } from './shell/SessionContext';
import { ThemeProvider } from './theme/ThemeProvider';

const ActivePage: React.FC = () => {
  const { activeTab } = useSession();

  switch (activeTab) {
    case 'bootstrap':
      return <BootstrapPage />;
    case 'stages':
      return <StagesPage />;
    case 'account':
      return <AccountPage />;
    case 'squad':
      return <SquadPage />;
    case 'solver':
      return <SolverPage />;
    case 'result':
      return <ResultPage />;
    default:
      return <BootstrapPage />;
  }
};

export const App: React.FC = () => (
  <ThemeProvider>
    <SessionProvider>
      <AppShell>
        <ActivePage />
      </AppShell>
    </SessionProvider>
  </ThemeProvider>
);

export default App;
