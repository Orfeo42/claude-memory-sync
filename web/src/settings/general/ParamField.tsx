import { Badge, Button, Code, Grid, Group, Stack, Text } from "@mantine/core";
import { useId } from "react";
import type { JSX } from "react";
import type { Param } from "../../types";
import { keyInWords } from "../../ui/names";
import { ParamControl } from "./ParamControl";

type Props = {
  param: Param;
  value: string;
  error: string | undefined;
  disabled: boolean;
  onChange: (value: string) => void;
  onReset: () => void;
};

const defaultText = (param: Param): string => {
  if (param.default === "") {
    return "empty";
  }
  if (param.kind === "bool") {
    return param.default === "true" ? "On" : "Off";
  }
  return param.kind === "model" ? keyInWords(param.default) : param.default;
};

export const ParamField = ({
  param,
  value,
  error,
  disabled,
  onChange,
  onReset,
}: Props): JSX.Element => {
  const id = useId();
  const helpId = useId();

  return (
    <Grid gap="md">
      <Grid.Col span={{ base: 12, md: 5 }}>
        <Stack gap={4}>
          <Text component="label" htmlFor={id} fw={600}>
            {param.title}
          </Text>
          <Text id={helpId} c="dimmed">
            {param.description}
          </Text>
          <Text size="sm" c="dimmed" ff="monospace" style={{ overflowWrap: "anywhere" }}>
            {param.key}
          </Text>
        </Stack>
      </Grid.Col>
      <Grid.Col span={{ base: 12, md: 7 }}>
        <Stack gap="xs">
          <ParamControl
            param={param}
            id={id}
            describedBy={helpId}
            value={value}
            invalid={error !== undefined}
            disabled={disabled}
            onChange={onChange}
          />
          {error !== undefined ? (
            <Text c="var(--mantine-color-error)" role="alert">
              {error}
            </Text>
          ) : null}
          {param.overridden ? (
            <Stack gap="xs" align="flex-start">
              <Group gap="sm">
                <Badge variant="light">Changed from default</Badge>
                {param.kind === "lines" ? null : (
                  <Text c="dimmed" style={{ overflowWrap: "anywhere" }}>
                    {`Default: ${defaultText(param)}`}
                  </Text>
                )}
              </Group>
              {param.kind === "lines" ? (
                <>
                  <Text c="dimmed">Default:</Text>
                  <Code block fz="sm" w="100%">
                    {defaultText(param)}
                  </Code>
                </>
              ) : null}
              <Button
                variant="default"
                size="compact-md"
                disabled={disabled}
                aria-label={`Reset ${param.title} to default`}
                onClick={onReset}
              >
                Reset to default
              </Button>
            </Stack>
          ) : null}
        </Stack>
      </Grid.Col>
    </Grid>
  );
};
