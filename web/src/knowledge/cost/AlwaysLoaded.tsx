import { Card, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import type { JSX, ReactNode } from "react";
import type { FootprintGlobal } from "../../types";
import { Bytes } from "../../ui/Bytes";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";

type StatProps = {
  label: string;
  value: ReactNode;
  text: string;
};

const Stat = ({ label, value, text }: StatProps): JSX.Element => (
  <Stack gap={2} role="group" aria-label={label}>
    <Text fw={600}>{label}</Text>
    <Title order={3}>{value}</Title>
    <Text c="dimmed">{text}</Text>
  </Stack>
);

export type Total =
  | { status: "loading" }
  | { status: "error"; message: string; retry: () => void }
  | { status: "ready"; bytes: number };

type Props = {
  total: Total;
  global: FootprintGlobal;
};

export const AlwaysLoaded = ({ total, global }: Props): JSX.Element => (
  <Card withBorder component="section" aria-label="Every session" p="lg">
    <Stack gap="lg">
      <Stack gap={4}>
        <Title order={3}>Loaded in every session</Title>
        {total.status === "loading" ? <Loading lines={1} /> : null}
        {total.status === "error" ? <ErrorState message={total.message} onRetry={total.retry} /> : null}
        {total.status === "ready" ? (
          <Text fz="3rem" fw={700} lh={1.1}>
            <Bytes value={total.bytes} />
          </Text>
        ) : null}
        <Text c="dimmed">Every session reads this before you type anything.</Text>
      </Stack>
      <SimpleGrid cols={{ base: 1, xs: 2, lg: 4 }} spacing="lg">
        <Stat
          label="Instructions"
          value={<Bytes value={global.instructions_bytes} />}
          text="Your main instructions file, always loaded."
        />
        <Stat
          label="Always-on rules"
          value={<Bytes value={global.rules_unconditional_bytes} />}
          text="Rules with no file pattern, always loaded."
        />
        <Stat
          label="Scoped rules"
          value={<Bytes value={global.rules_scoped_bytes} />}
          text="Loaded only when matching files are used."
        />
        <Stat label="Skills" value={global.skills} text="Read in full only when used." />
      </SimpleGrid>
    </Stack>
  </Card>
);
