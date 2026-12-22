import { Button, Group, Paper, TextInput } from "@mantine/core";
import { useState } from "react";
import type { JSX } from "react";
import type { SyncMachine } from "../../types";
import { ConfirmButton } from "../../ui/ConfirmButton";
import { isActive, replaceMessage } from "./access";

type Props = {
  machines: readonly SyncMachine[];
  busy: boolean;
  onAdd: (name: string) => Promise<boolean>;
};

export const AddMachine = ({ machines, busy, onAdd }: Props): JSX.Element => {
  const [input, setInput] = useState("");
  const name = input.trim();
  const replaces = machines.some((machine) => machine.id === name && isActive(machine.access));

  const add = async (): Promise<void> => {
    if (await onAdd(name)) {
      setInput("");
    }
  };

  return (
    <Paper withBorder p="lg">
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (!replaces && name !== "") {
            void add();
          }
        }}
      >
        <Group gap="sm" align="flex-end">
          <TextInput
            label="Add a machine"
            description="Name of the new machine. You get its token next."
            autoComplete="off"
            flex="0 1 24rem"
            value={input}
            disabled={busy}
            onChange={(event) => {
              setInput(event.target.value);
            }}
          />
          {replaces ? (
            <ConfirmButton
              label="Add machine"
              confirmLabel="Confirm new token"
              title="Replace the token?"
              message={replaceMessage(name)}
              danger
              disabled={busy}
              onConfirm={() => {
                void add();
              }}
            />
          ) : (
            <Button type="submit" disabled={busy || name === ""}>
              Add machine
            </Button>
          )}
        </Group>
      </form>
    </Paper>
  );
};
