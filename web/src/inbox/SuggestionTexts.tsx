import { Paper, Stack, Text, Title } from "@mantine/core";
import type { JSX } from "react";
import { RecognisedLines } from "../activity/RecognisedLines";
import type { HabitText } from "../types";
import classes from "./Inbox.module.css";

type Props = {
  suggested: HabitText;
  current: HabitText | null;
};

export const SuggestionTexts = ({ suggested, current }: Props): JSX.Element => {
  const versions =
    current === null
      ? [{ label: null, text: suggested }]
      : [
          { label: "Now", text: current },
          { label: "Suggested", text: suggested },
        ];
  const changed = (key: keyof HabitText): boolean =>
    current === null || JSON.stringify(current[key]) !== JSON.stringify(suggested[key]);

  return (
    <>
      {current !== null && changed("name") && (
        <Stack gap="sm" component="section">
          <Title order={4}>Name</Title>
          {versions.map(({ label, text }) => (
            <Stack key={label} gap={4}>
              <Text fw={600}>{label}</Text>
              <Text className={classes.prose}>{text.name}</Text>
            </Stack>
          ))}
        </Stack>
      )}
      {changed("definition") && (
        <Stack gap="sm" component="section">
          <Title order={4}>What goes wrong</Title>
          {versions.map(({ label, text }) => (
            <Stack key={label} gap={4}>
              {label !== null && <Text fw={600}>{label}</Text>}
              <Text className={classes.source}>{text.definition}</Text>
            </Stack>
          ))}
        </Stack>
      )}
      {changed("instead") && (
        <Stack gap="sm" component="section">
          <Title order={4}>What to do instead</Title>
          {versions.map(({ label, text }) => (
            <Stack key={label} gap={4}>
              {label !== null && <Text fw={600}>{label}</Text>}
              <Paper withBorder p="md" bg={label === "Now" ? undefined : "var(--mantine-primary-color-light)"}>
                <Text className={classes.source}>
                  {text.instead === "" ? "Nothing written yet." : text.instead}
                </Text>
              </Paper>
            </Stack>
          ))}
        </Stack>
      )}
      {(changed("signs") || changed("not_this")) && (
        <Stack gap="sm" component="section">
          <Title order={4}>How it is recognised</Title>
          {versions.map(({ label, text }) => (
            <Stack key={label} gap={4}>
              {label !== null && <Text fw={600}>{label}</Text>}
              <RecognisedLines
                signs={changed("signs") ? text.signs : []}
                notThis={changed("not_this") ? text.not_this : []}
              />
            </Stack>
          ))}
        </Stack>
      )}
    </>
  );
};
