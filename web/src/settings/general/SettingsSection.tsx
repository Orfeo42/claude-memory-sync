import { Button, Divider, Group, Paper, Stack, Text, Title } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useId, useState } from "react";
import type { JSX } from "react";
import { errorMessage, resetParam, saveParam } from "../../api";
import type { Param } from "../../types";
import { LeaveGuard } from "../../ui/LeaveGuard";
import { useSessionDraft } from "../../ui/useSessionDraft";
import { ParamField } from "./ParamField";

type Props = {
  title: string;
  params: readonly Param[];
  onSaved: (param: Param) => void;
};

const without = (map: ReadonlyMap<string, string>, key: string): Map<string, string> => {
  const next = new Map(map);
  next.delete(key);
  return next;
};

export const SettingsSection = ({ title, params, onSaved }: Props): JSX.Element => {
  const headingId = useId();
  const [drafts, setDrafts] = useState<ReadonlyMap<string, string>>(new Map());
  const [errors, setErrors] = useState<ReadonlyMap<string, string>>(new Map());
  const [busy, setBusy] = useState(false);

  useSessionDraft(`settings:${title}`, drafts.size > 0 ? Object.fromEntries(drafts) : undefined, (stored) => {
    if (typeof stored !== "object" || stored === null) {
      return;
    }
    const values = new Map<string, unknown>(Object.entries(stored));
    const restored = new Map<string, string>();
    for (const param of params) {
      const value = values.get(param.key);
      if (typeof value === "string" && value !== param.value) {
        restored.set(param.key, value);
      }
    }
    setDrafts(restored);
  });

  const change = (param: Param, value: string): void => {
    setErrors((current) => without(current, param.key));
    setDrafts((current) =>
      value === param.value ? without(current, param.key) : new Map(current).set(param.key, value),
    );
  };

  const discard = (): void => {
    setDrafts(new Map());
    setErrors(new Map());
  };

  const save = async (): Promise<void> => {
    setBusy(true);
    setErrors(new Map());
    let saved = 0;
    for (const [key, value] of drafts) {
      try {
        onSaved(await saveParam(key, value));
        setDrafts((current) => without(current, key));
        saved += 1;
      } catch (error: unknown) {
        setErrors((current) => new Map(current).set(key, errorMessage(error)));
      }
    }
    if (saved === drafts.size) {
      notifications.show({ color: "green", message: `${title} settings saved` });
    }
    setBusy(false);
  };

  const reset = async (param: Param): Promise<void> => {
    setBusy(true);
    setErrors((current) => without(current, param.key));
    try {
      onSaved(await resetParam(param.key));
      setDrafts((current) => without(current, param.key));
      notifications.show({ color: "green", message: `${param.title} reset to default` });
    } catch (error: unknown) {
      setErrors((current) => new Map(current).set(param.key, errorMessage(error)));
    }
    setBusy(false);
  };

  const failed = params.filter((param) => errors.has(param.key) && drafts.has(param.key));

  return (
    <Paper component="section" withBorder p="lg" aria-labelledby={headingId}>
      <LeaveGuard unsaved={drafts.size > 0} />
      <Title order={3} id={headingId} mb="md">
        {title}
      </Title>
      <Stack gap="lg">
        {params.map((param) => (
          <ParamField
            key={param.key}
            param={param}
            value={drafts.get(param.key) ?? param.value}
            error={errors.get(param.key)}
            disabled={busy}
            onChange={(value) => {
              change(param, value);
            }}
            onReset={() => {
              void reset(param);
            }}
          />
        ))}
      </Stack>
      {drafts.size > 0 ? (
        <Paper pos="sticky" bottom={0} pt="md" pb="xs" radius={0} style={{ zIndex: 2 }}>
          <Divider mb="md" />
          <Group justify="space-between" gap="sm">
            <Stack gap={0}>
              <Text fw={600} role="status">
                {drafts.size === 1 ? "1 unsaved change" : `${String(drafts.size)} unsaved changes`}
              </Text>
              {failed.length > 0 ? (
                <Text c="var(--mantine-color-error)" role="alert">
                  {`Could not save: ${failed.map((param) => param.title).join(", ")}`}
                </Text>
              ) : (
                <Text c="dimmed">Changes are lost if you leave this page without saving.</Text>
              )}
            </Stack>
            <Group gap="sm">
              <Button variant="default" disabled={busy} onClick={discard}>
                Discard
              </Button>
              <Button
                loading={busy}
                onClick={() => {
                  void save();
                }}
              >
                Save
              </Button>
            </Group>
          </Group>
        </Paper>
      ) : null}
    </Paper>
  );
};
