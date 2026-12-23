import { Anchor, Group } from "@mantine/core";
import { IconArrowLeft } from "@tabler/icons-react";
import type { JSX } from "react";

const ICON_SIZE = 20;
const ICON_GAP = 4;

type Props = {
  href: string;
  label: string;
};

export const BackLink = ({ href, label }: Props): JSX.Element => (
  <Anchor href={href} w="fit-content">
    <Group component="span" gap={ICON_GAP} wrap="nowrap">
      <IconArrowLeft size={ICON_SIZE} aria-hidden />
      {label}
    </Group>
  </Anchor>
);
