import { Stack, Text, Title } from "@mantine/core";
import { IconFolderOff } from "@tabler/icons-react";
import type { JSX } from "react";
import { getFootprint, getLibrary } from "../../api";
import { EmptyState } from "../../ui/EmptyState";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { PageHeader } from "../../ui/PageHeader";
import { RelativeTime } from "../../ui/RelativeTime";
import { useLoad } from "../../ui/useLoad";
import { AlwaysLoaded } from "./AlwaysLoaded";
import type { Total } from "./AlwaysLoaded";
import { ProjectTable } from "./ProjectTable";
import { RuleLinks } from "./RuleLinks";

const ICON_SIZE = 28;

export const CostPage = (): JSX.Element => {
  const footprint = useLoad(getFootprint, []);
  const library = useLoad(getLibrary, []);
  const total: Total =
    library.status === "ready"
      ? { status: "ready", bytes: library.data.always_loaded_bytes }
      : library;
  const header = (
    <PageHeader title="Cost" description="What your knowledge takes up in Claude's context." />
  );

  if (footprint.status !== "ready") {
    return (
      <>
        {header}
        {footprint.status === "loading" ? (
          <Loading />
        ) : (
          <ErrorState message={footprint.message} onRetry={footprint.retry} />
        )}
      </>
    );
  }
  const { global, projects, usage_since, usage_window_days, generated_at } = footprint.data;

  return (
    <Stack gap="xl">
      <div>
        {header}
        <AlwaysLoaded total={total} global={global} />
      </div>
      <Stack gap="sm" component="section" aria-label="By project">
        <Title order={3}>By project</Title>
        <Text c="dimmed">
          Notes are read on demand. Start context is the average size of a session's first request.
          Tokens per session is the average total used.
        </Text>
        {projects.length === 0 ? (
          <EmptyState
            icon={<IconFolderOff size={ICON_SIZE} />}
            title="No projects"
            text="Projects appear here once their notes are synced."
          />
        ) : (
          <ProjectTable projects={projects} />
        )}
        <Text c="dimmed">
          {usage_since === ""
            ? "Session figures: no usage data yet."
            : `Session figures: last ${String(usage_window_days)} days, data since ${usage_since}.`}{" "}
          Updated <RelativeTime value={generated_at} />.
        </Text>
      </Stack>
      <Stack gap="sm">
        <Title order={3}>Rules</Title>
        {library.status === "ready" ? <RuleLinks files={library.data.files} /> : null}
        {library.status === "loading" ? <Loading /> : null}
        {library.status === "error" ? (
          <Text c="dimmed">The rule list could not be loaded.</Text>
        ) : null}
      </Stack>
    </Stack>
  );
};
