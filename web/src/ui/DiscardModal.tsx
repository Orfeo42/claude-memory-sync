import { Button, Group, Modal, Stack, Text } from "@mantine/core";
import type { JSX } from "react";

type Props = {
  onKeep: () => void;
  onDiscard: () => void;
};

export const DiscardModal = ({ onKeep, onDiscard }: Props): JSX.Element => (
  <Modal opened onClose={onKeep} title="Discard your edit?" closeButtonProps={{ "aria-label": "Close" }}>
    <Stack>
      <Text>Your changes are not saved.</Text>
      <Group justify="flex-end">
        <Button variant="default" onClick={onKeep}>
          Keep editing
        </Button>
        <Button color="red.9" onClick={onDiscard}>
          Discard edit
        </Button>
      </Group>
    </Stack>
  </Modal>
);
