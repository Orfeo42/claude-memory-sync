import { Anchor, Stack, Text } from "@mantine/core";
import type { JSX } from "react";
import { hrefFor } from "../route";
import type { HabitCase } from "../types";
import { LongText } from "../ui/LongText";
import { projectLabel } from "../ui/names";
import { RelativeTime } from "../ui/RelativeTime";
import classes from "./ActivityPage.module.css";

type Props = {
  habitCase: HabitCase;
  secondName: string | undefined;
};

export const HabitCaseContent = ({ habitCase, secondName }: Props): JSX.Element => (
  <>
    <Text c="dimmed" style={{ overflowWrap: "anywhere" }}>
      {projectLabel(habitCase.project)}
      {" · "}
      <RelativeTime value={habitCase.at} />
    </Text>
    {habitCase.decided_at !== null && <Text fw={600}>Checked by you</Text>}
    <LongText content={habitCase.user} />
    {secondName !== undefined && (
      <Text size="sm" c="dimmed">
        Could also be: {secondName}
      </Text>
    )}
    {(habitCase.asked !== "" || habitCase.did !== "" || habitCase.said !== "") && (
      <details>
        <summary className={classes.summary}>What came before</summary>
        <Stack gap="xs" mt="xs">
          {habitCase.asked !== "" && (
            <>
              <Text fw={600}>Asked</Text>
              <LongText content={habitCase.asked} />
            </>
          )}
          {habitCase.did !== "" && (
            <>
              <Text fw={600}>Did</Text>
              <LongText content={habitCase.did} plain />
            </>
          )}
          {habitCase.said !== "" && (
            <>
              <Text fw={600}>Said</Text>
              <LongText content={habitCase.said} />
            </>
          )}
        </Stack>
      </details>
    )}
    {habitCase.afterward !== "" && (
      <details>
        <summary className={classes.summary}>What came after</summary>
        <LongText content={habitCase.afterward} />
      </details>
    )}
    <Anchor
      href={hrefFor({ section: "activity", view: "sessions", id: habitCase.session_id })}
      style={{ alignSelf: "flex-start" }}
    >
      Open in session
    </Anchor>
  </>
);
