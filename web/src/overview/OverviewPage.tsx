import { IconHammer } from "@tabler/icons-react";
import type { JSX } from "react";
import { EmptyState } from "../ui/EmptyState";
import { PageHeader } from "../ui/PageHeader";

export const OverviewPage = (): JSX.Element => (
  <>
    <PageHeader title="Overview" />
    <EmptyState
      icon={<IconHammer />}
      title="Being built"
      text="The overview page is being built."
    />
  </>
);
