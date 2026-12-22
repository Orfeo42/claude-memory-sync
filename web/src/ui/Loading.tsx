import { Skeleton, Stack } from "@mantine/core";
import type { JSX } from "react";

const DEFAULT_LINES = 4;
const LINE_HEIGHT = 20;

type Props = {
  lines?: number;
};

export const Loading = ({ lines = DEFAULT_LINES }: Props): JSX.Element => (
  <Stack gap="sm" role="status" aria-label="Loading">
    {Array.from({ length: lines }, (_, index) => (
      <Skeleton key={`line-${String(index)}`} height={LINE_HEIGHT} />
    ))}
  </Stack>
);
