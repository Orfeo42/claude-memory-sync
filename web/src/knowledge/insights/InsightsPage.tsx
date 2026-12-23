import { Badge, Button, SimpleGrid, Stack, Text } from "@mantine/core";
import type { JSX } from "react";
import { getGraphReport } from "../../api";
import type { GraphReport, NodeRef } from "../../types";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { PageHeader } from "../../ui/PageHeader";
import { ReloadAlert } from "../../ui/ReloadAlert";
import { useLoad } from "../../ui/useLoad";
import { projectLabel } from "../../ui/names";
import { KIND_LABELS } from "../network/labels";
import { InsightRow } from "./InsightRow";
import { InsightSection } from "./InsightSection";
import classes from "./Insights.module.css";

const INDENT_PX = 20;

const fileName = (id: string): string => id.slice(id.lastIndexOf("/") + 1);

const refDetail = (ref: NodeRef): string => `${KIND_LABELS[ref.kind]} · ${projectLabel(ref.project)}`;

type SectionsProps = {
  report: GraphReport;
};

const Sections = ({ report }: SectionsProps): JSX.Element => {
  const { counts } = report;

  return (
    <SimpleGrid cols={{ base: 1, lg: 2 }} spacing="md" verticalSpacing="md" style={{ alignItems: "start" }}>
      <InsightSection
        title="Broken links"
        count={counts.broken_links}
        why="These files point to something that does not exist. Open the file and fix or remove the link."
        emptyText="No broken links."
        rows={report.broken_links.map((link) => (
          <InsightRow
            key={`${link.source}|${link.target}`}
            id={link.source}
            name={fileName(link.source)}
            detail={link.source}
          >
            <Text>Missing: {link.target}</Text>
          </InsightRow>
        ))}
      />
      <InsightSection
        title="Notes without any link"
        count={counts.orphans}
        why="These notes link to no file and no file links to them. Topics do not count here. Link them from a related note, or delete them."
        emptyText="Every note has a link."
        rows={report.orphans.map((ref) => (
          <InsightRow key={ref.id} id={ref.id} name={ref.name} detail={refDetail(ref)} />
        ))}
      />
      <InsightSection
        title="Candidates to forget"
        count={counts.forget_candidates}
        why="These have not been used. Read them and delete the ones that no longer help."
        emptyText={report.usage_since === undefined ? "No usage data yet." : "Nothing to forget."}
        rows={report.forget_candidates.map((ref) => (
          <InsightRow key={ref.id} id={ref.id} name={ref.name} detail={refDetail(ref)} />
        ))}
      />
      <InsightSection
        title="Candidates for a global rule"
        count={counts.promotion}
        why="Several projects rely on these. Consider turning them into a rule that applies everywhere."
        emptyText="Nothing to promote."
        rows={report.promotion_candidates.map((hub) => (
          <InsightRow
            key={hub.id}
            id={hub.id}
            name={hub.name}
            detail={`${refDetail(hub)} · linked from ${String(hub.linking_projects)} projects`}
          />
        ))}
      />
      <InsightSection
        title="Most linked files"
        why="Much depends on these, so keep them accurate and short."
        emptyText="No links yet."
        rows={report.hubs.map((hub) => (
          <InsightRow
            key={hub.id}
            id={hub.id}
            name={hub.name}
            detail={`${refDetail(hub)} · ${String(hub.in_degree)} incoming links`}
          >
            {hub.promotion_candidate && <Badge variant="light">Global rule candidate</Badge>}
          </InsightRow>
        ))}
      />
      <InsightSection
        title="Files without a topic"
        count={counts.untopiced}
        grouped
        why="Notes outside every topic are harder to find. The next dream run can place them."
        emptyText="Every note has a topic."
        rows={report.untopiced.map((row) => (
          <li key={row.project} className={classes.row}>
            <Text className={classes.text}>{projectLabel(row.project)}</Text>
            <Text>{row.count} notes</Text>
          </li>
        ))}
      />
      <InsightSection
        title="Topics"
        count={counts.topics}
        why={`How knowledge is grouped: ${String(counts.roots)} top topics, ${String(counts.max_depth)} levels below them. A topic with very few entries may be worth merging.`}
        emptyText="No topics yet."
        rows={report.topics.map((topic) => (
          <InsightRow
            key={topic.id}
            id={topic.id}
            name={topic.slug}
            detail={`${String(topic.members)} own entries · ${String(topic.total)} including sub-topics`}
            indent={topic.depth * INDENT_PX}
          >
            <Text size="sm">{topic.description}</Text>
          </InsightRow>
        ))}
      />
    </SimpleGrid>
  );
};

export const InsightsPage = (): JSX.Element => {
  const report = useLoad(getGraphReport, []);
  const usage =
    report.status !== "ready"
      ? undefined
      : report.data.usage_since === undefined
        ? "No usage data yet, so nothing can be judged unused."
        : `Usage figures cover ${report.data.usage_since} until now.`;

  return (
    <Stack gap="md">
      <PageHeader
        title="Insights"
        {...(usage === undefined ? {} : { description: usage })}
        actions={
          report.status === "ready" ? (
            <Button variant="default" loading={report.reloading} onClick={report.reload}>
              Refresh
            </Button>
          ) : undefined
        }
      />
      {report.status === "loading" && <Loading lines={8} />}
      {report.status === "error" && <ErrorState message={report.message} onRetry={report.retry} />}
      {report.status === "ready" && (
        <>
          <ReloadAlert error={report.reloadError} onRetry={report.reload} />
          <Sections report={report.data} />
        </>
      )}
    </Stack>
  );
};
