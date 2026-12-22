import { Progress, Stack, Table, Text, Tooltip } from "@mantine/core";
import type { JSX } from "react";
import { projectLabel } from "../../graphStyle";
import type { FootprintProject } from "../../types";
import { Bytes } from "../../ui/Bytes";

const TABLE_MIN_WIDTH = 760;
const FULL = 100;
const NONE = "–";

const COMPACT = new Intl.NumberFormat("en", { notation: "compact", maximumFractionDigits: 1 });

const share = (value: number, largest: number): number =>
  largest === 0 ? 0 : (value / largest) * FULL;

type Props = {
  projects: readonly FootprintProject[];
};

export const ProjectTable = ({ projects }: Props): JSX.Element => {
  const largestNotes = Math.max(0, ...projects.map((project) => project.notes_bytes));
  const largestStart = Math.max(0, ...projects.map((project) => project.start_context_avg));

  return (
    <Table.ScrollContainer minWidth={TABLE_MIN_WIDTH}>
      <Table verticalSpacing="sm" highlightOnHover aria-label="Projects">
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Project</Table.Th>
            <Table.Th w="22%">Notes size</Table.Th>
            <Table.Th ta="right">Notes</Table.Th>
            <Table.Th ta="right">Sessions</Table.Th>
            <Table.Th w="22%">Start context</Table.Th>
            <Table.Th ta="right">Tokens per session</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {projects.map((project) => (
            <Table.Tr key={project.key}>
              <Table.Th scope="row">
                <Tooltip label={project.key} events={{ hover: true, focus: true, touch: true }}>
                  <Text span fw={600} tabIndex={0}>
                    {projectLabel(project.key)}
                  </Text>
                </Tooltip>
              </Table.Th>
              <Table.Td>
                <Stack gap={4}>
                  <Text>
                    <Bytes value={project.notes_bytes} />
                  </Text>
                  <Progress value={share(project.notes_bytes, largestNotes)} aria-hidden />
                </Stack>
              </Table.Td>
              <Table.Td ta="right">{project.entries}</Table.Td>
              <Table.Td ta="right">{project.sessions === 0 ? NONE : project.sessions}</Table.Td>
              <Table.Td>
                {project.sessions === 0 ? (
                  NONE
                ) : (
                  <Stack gap={4}>
                    <Text>{`${COMPACT.format(project.start_context_avg)} tokens`}</Text>
                    <Progress
                      color="teal"
                      value={share(project.start_context_avg, largestStart)}
                      aria-hidden
                    />
                  </Stack>
                )}
              </Table.Td>
              <Table.Td ta="right">
                {project.sessions === 0 ? NONE : COMPACT.format(project.tokens_per_session)}
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
};
