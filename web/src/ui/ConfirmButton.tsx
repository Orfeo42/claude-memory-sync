import { Button, Group, Modal, Stack, Text } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import type { JSX } from "react";

type Props = {
  label: string;
  title: string;
  message: string;
  confirmLabel?: string;
  danger?: boolean;
  redTrigger?: boolean;
  disabled?: boolean;
  loading?: boolean;
  onConfirm: () => void;
};

export const ConfirmButton = ({
  label,
  title,
  message,
  confirmLabel = label,
  danger = false,
  redTrigger = false,
  disabled = false,
  loading = false,
  onConfirm,
}: Props): JSX.Element => {
  const [opened, { open, close }] = useDisclosure(false);
  const color = danger ? "red.9" : "indigo";

  const confirm = (): void => {
    close();
    onConfirm();
  };

  return (
    <>
      <Button
        variant={redTrigger ? "filled" : "default"}
        {...(redTrigger ? { color: "red.9" } : {})}
        disabled={disabled}
        loading={loading}
        onClick={open}
      >
        {label}
      </Button>
      {opened ? (
        <Modal opened onClose={close} title={title} closeButtonProps={{ "aria-label": "Close" }}>
          <Stack>
            <Text>{message}</Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={close}>
                Cancel
              </Button>
              <Button color={color} onClick={confirm}>
                {confirmLabel}
              </Button>
            </Group>
          </Stack>
        </Modal>
      ) : null}
    </>
  );
};
