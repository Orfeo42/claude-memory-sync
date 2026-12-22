import { MantineProvider } from "@mantine/core";
import { Notifications } from "@mantine/notifications";
import { lazy, Suspense } from "react";
import type { JSX } from "react";
import { ActivityPage } from "./activity/ActivityPage";
import { InboxPage } from "./inbox/InboxPage";
import { CostPage } from "./knowledge/cost/CostPage";
import { FilesPage } from "./knowledge/files/FilesPage";
import { InsightsPage } from "./knowledge/insights/InsightsPage";
import { OverviewPage } from "./overview/OverviewPage";
import { useRoute } from "./route";
import type { Route } from "./route";
import { GeneralPage } from "./settings/general/GeneralPage";
import { MachinesPage } from "./settings/machines/MachinesPage";
import { PromptsPage } from "./settings/prompts/PromptsPage";
import { SchedulesPage } from "./settings/schedules/SchedulesPage";
import { Shell } from "./shell/Shell";
import { cssVariablesResolver, theme } from "./theme";
import { Loading } from "./ui/Loading";

const NetworkPage = lazy(async () => {
  const module = await import("./knowledge/network/NetworkPage");
  return { default: module.NetworkPage };
});

const Page = ({ route }: { route: Route }): JSX.Element => {
  switch (route.section) {
    case "overview":
      return <OverviewPage />;
    case "inbox":
      return <InboxPage id={route.id} />;
    case "activity":
      return <ActivityPage id={route.id} />;
    case "knowledge":
      if (route.page === "files") {
        return <FilesPage path={route.path} />;
      }
      if (route.page === "network") {
        return (
          <Suspense fallback={<Loading />}>
            <NetworkPage id={route.id} />
          </Suspense>
        );
      }
      if (route.page === "insights") {
        return <InsightsPage />;
      }
      return <CostPage />;
    case "settings":
      switch (route.page) {
        case "general":
          return <GeneralPage />;
        case "schedules":
          return <SchedulesPage />;
        case "machines":
          return <MachinesPage />;
        case "prompts":
          return <PromptsPage name={route.name} />;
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
        <Page route={route} />
      </Shell>
    </MantineProvider>
  );
};
