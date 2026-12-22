import { SimpleGrid, Stack, Text } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { IconDevices } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { errorMessage, getSyncMachines, issueMachineToken, revokeMachineAccess } from "../../api";
import type { SyncMachines } from "../../types";
import { EmptyState } from "../../ui/EmptyState";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { PageHeader } from "../../ui/PageHeader";
import { ReloadAlert } from "../../ui/ReloadAlert";
import { useLoad } from "../../ui/useLoad";
import { AddMachine } from "./AddMachine";
import { IssuedTokenDialog } from "./IssuedTokenDialog";
import { MachineCard } from "./MachineCard";
import { ServerLists } from "./ServerLists";

type IssuedView = {
  machine: string;
  token: string;
  added: boolean;
};

type ViewProps = {
  data: SyncMachines;
  onChanged: () => void;
  onIssued: (issued: IssuedView) => void;
};

const MachinesView = ({ data, onChanged, onIssued }: ViewProps): JSX.Element => {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const issue = async (name: string): Promise<boolean> => {
    setBusy(true);
    setError(null);
    const added = !data.machines.some(
      (machine) => machine.id === name && machine.last_push !== null,
    );
    try {
      const result = await issueMachineToken(name);
      onIssued({ machine: name, token: result.token, added });
      setBusy(false);
      onChanged();
      return true;
    } catch (issueError: unknown) {
      setError(errorMessage(issueError));
      setBusy(false);
      return false;
    }
  };

  const revoke = async (machine: string, accessId: string): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      await revokeMachineAccess(accessId);
      notifications.show({ color: "green", message: `Token of ${machine} revoked` });
      onChanged();
    } catch (revokeError: unknown) {
      setError(errorMessage(revokeError));
    }
    setBusy(false);
  };

  return (
    <Stack gap="lg">
      <AddMachine machines={data.machines} busy={busy} onAdd={issue} />
      {error !== null ? (
        <Text c="var(--mantine-color-error)" role="alert">
          {error}
        </Text>
      ) : null}
      {data.machines.length === 0 ? (
        <EmptyState
          icon={<IconDevices />}
          title="No machines yet"
          text="Add a machine to get the token its sync agent needs."
        />
      ) : (
        <SimpleGrid cols={{ base: 1, lg: 2 }} spacing="lg">
          {data.machines.map((machine) => (
            <MachineCard
              key={machine.id}
              machine={machine}
              busy={busy}
              onIssue={(name) => {
                void issue(name);
              }}
              onRevoke={(name, accessId) => {
                void revoke(name, accessId);
              }}
            />
          ))}
        </SimpleGrid>
      )}
      <ServerLists server={data.server} />
    </Stack>
  );
};

export const MachinesPage = (): JSX.Element => {
  const machines = useLoad(getSyncMachines, []);
  const [issued, setIssued] = useState<IssuedView | null>(null);

  return (
    <>
      <PageHeader
        title="Machines"
        description="Each machine decides in its own config file what it sends and receives. This page only shows it."
      />
      {machines.status === "loading" ? <Loading /> : null}
      {machines.status === "error" ? (
        <ErrorState message={machines.message} onRetry={machines.retry} />
      ) : null}
      {machines.status === "ready" ? (
        <>
          <ReloadAlert error={machines.reloadError} onRetry={machines.reload} />
          <MachinesView data={machines.data} onChanged={machines.reload} onIssued={setIssued} />
        </>
      ) : null}
      {issued !== null ? (
        <IssuedTokenDialog
          machine={issued.machine}
          token={issued.token}
          added={issued.added}
          onClose={() => {
            setIssued(null);
          }}
        />
      ) : null}
    </>
  );
};
