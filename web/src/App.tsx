import { lazy, Suspense } from "react";
import type { JSX } from "react";
import { ChangesPage } from "./ChangesPage";
import { FootprintPage } from "./FootprintPage";
import { KnowledgePage } from "./KnowledgePage";
import { LibraryPage } from "./LibraryPage";
import { PromptsPage } from "./PromptsPage";
import { ProposalsPage } from "./ProposalsPage";
import { RunsPage } from "./RunsPage";
import { SettingsPage } from "./SettingsPage";
import { TABS, useRoute } from "./route";
import type { Route } from "./route";

const GraphPage = lazy(async () => {
  const module = await import("./GraphPage");
  return { default: module.GraphPage };
});

const LABELS = {
  knowledge: "Knowledge",
  library: "Library",
  proposals: "Proposals",
  runs: "Runs",
  changes: "Changes",
  prompts: "Prompts",
  settings: "Settings",
  footprint: "Footprint",
  graph: "Graph",
} as const;

type PageProps = {
  route: Route;
};

const Page = ({ route }: PageProps): JSX.Element => {
  switch (route.tab) {
    case "knowledge":
      return <KnowledgePage selectedId={route.id} />;
    case "library":
      return <LibraryPage path={route.id} />;
    case "proposals":
      return <ProposalsPage />;
    case "runs":
      return <RunsPage id={route.id} />;
    case "changes":
      return <ChangesPage />;
    case "prompts":
      return <PromptsPage name={route.id} />;
    case "settings":
      return <SettingsPage />;
    case "footprint":
      return <FootprintPage />;
    case "graph":
      return (
        <Suspense fallback={<p className="hint">Loading…</p>}>
          <GraphPage selectedId={route.id} />
        </Suspense>
      );
  }
};

export const App = (): JSX.Element => {
  const route = useRoute();

  return (
    <div className="app">
      <nav className="topnav" aria-label="Sections">
        <strong className="brand">Synth</strong>
        {TABS.map((tab) => (
          <a
            key={tab}
            href={`#/${tab}`}
            aria-current={route.tab === tab ? "page" : undefined}
          >
            {LABELS[tab]}
          </a>
        ))}
      </nav>
      <main className="content">
        <Page route={route} />
      </main>
    </div>
  );
};
