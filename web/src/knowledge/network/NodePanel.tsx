import {
  Anchor,
  Badge,
  Button,
  CloseButton,
  Group,
  Paper,
  Stack,
  Text,
  Title,
} from "@mantine/core";
import type { JSX } from "react";
import { ApiError, getGraphNode } from "../../api";
import { formatUnixTime, stripFrontmatter } from "../../format";
import { hrefFor } from "../../route";
import type { NodeDetail } from "../../types";
import { Bytes } from "../../ui/Bytes";
import { CodePath } from "../../ui/CodePath";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { Markdown } from "../../ui/Markdown";
import { useLoad } from "../../ui/useLoad";
import { projectLabel } from "../../ui/names";
import { KIND_LABELS } from "./labels";
import { NeighbourList } from "./NeighbourList";
import { TopicPageView } from "./TopicPageView";
import classes from "./Network.module.css";

const NOT_FOUND = 404;

const loadNode = async (id: string, signal: AbortSignal): Promise<NodeDetail | null> => {
  try {
    return await getGraphNode(id, signal);
  } catch (error: unknown) {
    if (error instanceof ApiError && error.status === NOT_FOUND) {
      return null;
    }
    throw error;
  }
};

type FactProps = {
  term: string;
  value: string;
};

const Fact = ({ term, value }: FactProps): JSX.Element => (
  <div className={classes.fact}>
    <Text component="dt" c="dimmed">
      {term}
    </Text>
    <Text component="dd">{value}</Text>
  </div>
);

type DetailProps = {
  detail: NodeDetail;
};

const Detail = ({ detail }: DetailProps): JSX.Element => {
  const { node, content, links_out, links_in, broken, page } = detail;
  const isTopic = node.kind === "topic";

  return (
    <Stack gap="md">
      {node.description !== "" && <Text>{node.description}</Text>}
      <dl className={classes.facts}>
        {!isTopic && <Fact term="Project" value={projectLabel(node.project)} />}
        <Fact term="Connections" value={String(node.connections)} />
        {isTopic ? (
          <>
            <Fact term="Own entries" value={String(node.members ?? 0)} />
            <Fact term="Entries beneath" value={String(node.total)} />
            <Fact term="Level" value={String(node.depth)} />
          </>
        ) : (
          <>
            <Fact term="Uses (90 days)" value={String(node.uses)} />
            <Fact term="Last used" value={node.last_used ?? "Never"} />
            <Fact term="Last changed" value={formatUnixTime(node.last_commit)} />
          </>
        )}
      </dl>
      {node.topic_ids.length > 0 && (
        <Group gap="xs" aria-label="Topics" role="group">
          {node.topic_ids.map((id, index) => (
            <Badge
              key={id}
              variant="light"
              color="orange"
              component="a"
              href={hrefFor({ section: "knowledge", page: "network", id })}
              className={classes.topic}
            >
              {node.topics[index]}
            </Badge>
          ))}
        </Group>
      )}
      {broken.length > 0 && (
        <Stack gap={4} component="section" aria-label="Broken links">
          <Title order={4}>Broken links</Title>
          {broken.map((target) => (
            <Group key={target} gap="xs">
              <Text size="sm">Missing</Text>
              <CodePath path={target} />
            </Group>
          ))}
        </Stack>
      )}
      {isTopic && page !== undefined ? (
        <TopicPageView page={page} />
      ) : (
        <>
          <NeighbourList title="Links out" items={links_out} />
          <NeighbourList title="Links in" items={links_in} />
        </>
      )}
      {!isTopic && (
        <Stack gap="xs" component="section" aria-label="Content">
          <Group justify="space-between">
            <Title order={4}>Content</Title>
            <Text size="sm" c="dimmed">
              <Bytes value={node.bytes} />, {node.lines} lines
            </Text>
          </Group>
          <div className={classes.preview} tabIndex={0}>
            <Markdown content={stripFrontmatter(content)} />
          </div>
        </Stack>
      )}
      <CodePath path={node.id} />
    </Stack>
  );
};

type Props = {
  id: string;
  focused: boolean;
  onFocus: () => void;
  onClose: () => void;
};

export const NodePanel = ({ id, focused, onFocus, onClose }: Props): JSX.Element => {
  const state = useLoad((signal) => loadNode(id, signal), [id]);
  const detail = state.status === "ready" && !state.reloading ? state.data : null;

  return (
    <Paper component="aside" aria-label="Selected item" withBorder p="md" className={classes.panel}>
      <Stack gap="md">
        <Group justify="space-between" align="flex-start" wrap="nowrap">
          <Stack gap={4}>
            {detail !== null && (
              <Text size="sm" c="dimmed">
                {KIND_LABELS[detail.node.kind]}
              </Text>
            )}
            <Title order={3} className={classes.title}>
              {detail === null ? "Selected item" : detail.node.name}
            </Title>
          </Stack>
          <CloseButton aria-label="Close panel" onClick={onClose} />
        </Group>
        <Group gap="sm">
          <Button onClick={onFocus} disabled={focused}>
            Focus on neighbourhood
          </Button>
          <Anchor href={hrefFor({ section: "knowledge", page: "files", path: id })}>
            Open in Files
          </Anchor>
        </Group>
        {state.status === "error" && <ErrorState message={state.message} onRetry={state.retry} />}
        {(state.status === "loading" || (state.status === "ready" && state.reloading)) && <Loading />}
        {state.status === "ready" && !state.reloading && state.data === null && (
          <Text c="dimmed">This item was not found.</Text>
        )}
        {detail !== null && <Detail detail={detail} />}
      </Stack>
    </Paper>
  );
};
