import { MantineProvider } from "@mantine/core";
import { Notifications } from "@mantine/notifications";
import { lazy, Suspense } from "react";
import type { JSX } from "react";
import { hrefFor, useRoute } from "./route";
import type { Route } from "./route";
import { Shell } from "./shell/Shell";
import { cssVariablesResolver, theme } from "./theme";
import { Loading } from "./ui/Loading";
import { PageBoundary } from "./ui/PageBoundary";

const ActivityPage = lazy(async () => {
  const module = await import("./activity/ActivityPage");
  return { default: module.ActivityPage };
});

const InboxPage = lazy(async () => {
  const module = await import("./inbox/InboxPage");
  return { default: module.InboxPage };
});

const CostPage = lazy(async () => {
  const module = await import("./knowledge/cost/CostPage");
  return { default: module.CostPage };
});

const FilesPage = lazy(async () => {
  const module = await import("./knowledge/files/FilesPage");
  return { default: module.FilesPage };
});

const InsightsPage = lazy(async () => {
  const module = await import("./knowledge/insights/InsightsPage");
  return { default: module.InsightsPage };
});

const NetworkPage = lazy(async () => {
  const module = await import("./knowledge/network/NetworkPage");
  return { default: module.NetworkPage };
});

const OverviewPage = lazy(async () => {
  const module = await import("./overview/OverviewPage");
  return { default: module.OverviewPage };
});

const GeneralPage = lazy(async () => {
  const module = await import("./settings/general/GeneralPage");
  return { default: module.GeneralPage };
});

const MachinesPage = lazy(async () => {
  const module = await import("./settings/machines/MachinesPage");
  return { default: module.MachinesPage };
});

const PromptEditor = lazy(async () => {
  const module = await import("./settings/prompts/PromptEditor");
  return { default: module.PromptEditor };
});

const FlowsPage = lazy(async () => {
  const module = await import("./settings/flows/FlowsPage");
  return { default: module.FlowsPage };
});

const Page = ({ route }: { route: Route }): JSX.Element => {
  switch (route.section) {
    case "overview":
      return <OverviewPage />;
    case "inbox":
      return <InboxPage id={route.id} habit={route.habit} />;
    case "activity":
      return (
        <ActivityPage
          view={route.view}
          id={route.id}
          place={route.view === "sessions" ? route.place : undefined}
        />
      );
    case "knowledge":
      if (route.page === "files") {
        return <FilesPage path={route.path} />;
      }
      if (route.page === "network") {
        return <NetworkPage id={route.id} />;
      }
      if (route.page === "insights") {
        return <InsightsPage />;
      }
      return <CostPage />;
    case "settings":
      switch (route.page) {
        case "general":
          return <GeneralPage />;
        case "flows":
          return <FlowsPage flow={route.flow} />;
        case "machines":
          return <MachinesPage />;
        case "prompts":
          return <PromptEditor key={route.name} name={route.name} />;
      }
  }
};

export const App = (): JSX.Element => {
  const route = useRoute();

  return (
    <MantineProvider
      theme={theme}
      cssVariablesResolver={cssVariablesResolver}
      defaultColorScheme="auto"
    >
      <Notifications />
      <Shell route={route}>
        <PageBoundary resetKey={hrefFor(route)}>
          <Suspense fallback={<Loading />}>
            <Page route={route} />
          </Suspense>
        </PageBoundary>
      </Shell>
    </MantineProvider>
  );
};
