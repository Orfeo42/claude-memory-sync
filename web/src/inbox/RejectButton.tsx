import { Button, Group, Modal, Stack, Textarea } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { useState } from "react";
import type { JSX } from "react";

const REASON_MAX_LENGTH = 2000;
const REASON_ROWS = 3;

type Props = {
  loading: boolean;
  disabled: boolean;
  onReject: (reason: string) => void;
};

export const RejectButton = ({ loading, disabled, onReject }: Props): JSX.Element => {
  const [opened, { open, close }] = useDisclosure(false);
  const [reason, setReason] = useState("");

  return (
    <>
      <Button variant="default" size="md" loading={loading} disabled={disabled} onClick={open}>
        Reject
      </Button>
      {opened ? (
        <Modal
          opened
          onClose={close}
          title="Reject this proposal"
          closeButtonProps={{ "aria-label": "Close" }}
        >
          <Stack>
            <Textarea
              label="Reason (optional)"
              rows={REASON_ROWS}
              maxLength={REASON_MAX_LENGTH}
              value={reason}
              data-autofocus
              onChange={(event) => {
                setReason(event.currentTarget.value);
              }}
            />
            <Group justify="flex-end">
              <Button variant="default" onClick={close}>
                Cancel
              </Button>
              <Button
                color="red.9"
                onClick={() => {
                  close();
                  onReject(reason.trim());
                }}
              >
                Reject proposal
              </Button>
            </Group>
          </Stack>
        </Modal>
      ) : null}
    </>
  );
};
