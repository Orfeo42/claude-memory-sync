import { lazy, Suspense, useCallback, useEffect, useState } from "react";
import type { JSX } from "react";
import { getSettings } from "./api";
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
import type { Param } from "./types";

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
  onParamSaved: (param: Param) => void;
};

const Page = ({ route, onParamSaved }: PageProps): JSX.Element => {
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
      return <SettingsPage onParamSaved={onParamSaved} />;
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
  const requested = useRoute();
  const [knowledgePages, setKnowledgePages] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    const load = async (): Promise<void> => {
      try {
        const settings = await getSettings(controller.signal);
        setKnowledgePages(
          settings.params.some(
            (param) => param.key === "knowledge_pages" && param.value === "true",
          ),
        );
      } catch {
        setKnowledgePages(false);
      }
    };
    void load();
    return () => {
      controller.abort();
    };
  }, []);

  const onParamSaved = useCallback((param: Param): void => {
    if (param.key === "knowledge_pages") {
      setKnowledgePages(param.value === "true");
    }
  }, []);

  const route: Route =
    requested.tab === "knowledge" && !knowledgePages
      ? { tab: "proposals", id: null }
      : requested;
  const tabs = TABS.filter((tab) => tab !== "knowledge" || knowledgePages);

  return (
    <div className="app">
      <nav className="topnav" aria-label="Sections">
        <strong className="brand">Synth</strong>
        {tabs.map((tab) => (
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
        <Page route={route} onParamSaved={onParamSaved} />
      </main>
    </div>
  );
};
