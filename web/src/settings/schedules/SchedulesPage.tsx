import { IconCalendarTime } from "@tabler/icons-react";
import { Anchor } from "@mantine/core";
import type { JSX } from "react";
import { hrefFor } from "../../route";
import { EmptyState } from "../../ui/EmptyState";
import { PageHeader } from "../../ui/PageHeader";

export const SchedulesPage = (): JSX.Element => (
  <>
    <PageHeader title="Schedules" />
    <EmptyState
      icon={<IconCalendarTime />}
      title="Being built"
      text="Until this page is ready, schedules are edited on the Activity page."
      action={<Anchor href={hrefFor({ section: "activity", id: null })}>Open Activity</Anchor>}
    />
  </>
);
