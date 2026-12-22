import { Anchor, Card, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import type { JSX } from "react";
import { hrefFor } from "../route";
import type { OverviewStore } from "../types";
import { Bytes } from "../ui/Bytes";

type Props = {
  store: OverviewStore;
};

export const StoreSection = ({ store }: Props): JSX.Element => {
  const tiles = [
    { label: "Files", value: store.files.toLocaleString("en") },
    { label: "Topics", value: store.topics.toLocaleString("en") },
    { label: "Projects", value: store.projects.toLocaleString("en") },
    { label: "Total size", value: <Bytes value={store.bytes} /> },
    { label: "Loaded by every session", value: <Bytes value={store.always_loaded_bytes} /> },
  ];

  return (
    <Stack component="section" gap="md" aria-labelledby="store-title">
      <Title order={3} id="store-title">
        Store
      </Title>
      <SimpleGrid cols={{ base: 2, sm: 3, lg: 5 }} spacing="md">
        {tiles.map((tile) => (
          <Card key={tile.label} withBorder component="dl" m={0}>
            <Text component="dt" c="dimmed">
              {tile.label}
            </Text>
            <Text component="dd" m={0} fz="h2" fw={700}>
              {tile.value}
            </Text>
          </Card>
        ))}
      </SimpleGrid>
      <Anchor href={hrefFor({ section: "knowledge", page: "cost" })} w="fit-content">
        See what sessions cost
      </Anchor>
    </Stack>
  );
};
