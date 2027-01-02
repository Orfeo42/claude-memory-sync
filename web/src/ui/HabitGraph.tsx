import { LineChart } from "@mantine/charts";
import { Paper, Stack, Table, Text, VisuallyHidden } from "@mantine/core";
import type { JSX } from "react";
import type { HabitWeek } from "../types";
import classes from "./HabitGraph.module.css";
import { casesText, habitPoints, weekCount, weekLabel } from "./habitWeeks";

const MIN_RATED_WEEKS = 2;
const RATE_DIGITS = 1;
const LOWEST_SCALE = 1;
const LINE_WIDTH = 2;
const DOT_RADIUS = 4;
const SMALL_HEIGHT = 48;
const LARGE_HEIGHT = 220;
const DOT_MARGIN = DOT_RADIUS + LINE_WIDTH;
const LABEL_MARGIN = 24;
const LINE_COLOR = "var(--mantine-primary-color-light-color)";
const TOO_FEW = "too few messages";
const NOT_COUNTED = "not counted yet";
const NO_COUNT = "–";

const missingRateText = (cases: number | null): string => (cases === null ? NOT_COUNTED : TOO_FEW);

type Props = {
  habitId: string | null;
  weeks: readonly HabitWeek[];
  yMax: number;
  size: "small" | "large";
};

export const HabitGraph = ({ habitId, weeks, yMax, size }: Props): JSX.Element | null => {
  const large = size === "large";
  const points = habitPoints(weeks, habitId);
  const drawn = points.filter((point) => point.rate !== null).length >= MIN_RATED_WEEKS;
  if (!drawn && !large) {
    return null;
  }
  const readWeeks = weeks.filter((week) => week.messages > 0);

  return (
    <Stack component={large ? "div" : "span"} gap="sm">
      {drawn ? (
        <>
          <div aria-hidden>
            <LineChart
              h={large ? LARGE_HEIGHT : SMALL_HEIGHT}
              data={points}
              dataKey="week"
              series={[{ name: "rate", color: LINE_COLOR }]}
              curveType="linear"
              connectNulls={false}
              strokeWidth={LINE_WIDTH}
              dotProps={{ r: DOT_RADIUS }}
              withXAxis={large}
              withYAxis={large}
              withTooltip={large}
              gridAxis={large ? "x" : "none"}
              textColor="var(--mantine-color-text)"
              accessibilityLayer={false}
              yAxisProps={{ domain: [0, Math.max(LOWEST_SCALE, Math.ceil(yMax))] }}
              lineChartProps={{
                margin: { top: DOT_MARGIN, right: large ? LABEL_MARGIN : DOT_MARGIN, bottom: DOT_MARGIN, left: DOT_MARGIN },
              }}
              tooltipProps={{
                content: ({ label }) => {
                  const point = points.find((item) => item.week === label);
                  return point === undefined ? null : (
                    <Paper withBorder p="xs" shadow="sm">
                      <Text size="sm" fw={600}>
                        Week of {point.week}
                      </Text>
                      <Text size="sm">
                        {point.rate === null
                          ? missingRateText(point.cases)
                          : `${point.rate.toFixed(RATE_DIGITS)} per 100 messages`}
                      </Text>
                      {point.cases !== null && <Text size="sm">{casesText(point.cases)}</Text>}
                    </Paper>
                  );
                },
              }}
            />
          </div>
          <VisuallyHidden>
            {`Corrections per 100 messages: ${points
              .map((point) => `week of ${point.week}: ${point.rate?.toFixed(RATE_DIGITS) ?? missingRateText(point.cases)}`)
              .join(", ")}`}
          </VisuallyHidden>
        </>
      ) : (
        <Text c="dimmed">
          {habitId === null
            ? "The graph needs two full weeks with at least 50 messages each."
            : "The graph needs two full weeks with at least 50 messages each, counted from the week after the habit was added."}
        </Text>
      )}
      {large && readWeeks.length > 0 && (
        <details>
          <summary className={classes.summary}>Show as table</summary>
          <Table>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Week</Table.Th>
                <Table.Th>Messages</Table.Th>
                <Table.Th>Cases</Table.Th>
                <Table.Th>Per 100 messages</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {readWeeks.map((week) => {
                const count = weekCount(week, habitId);
                return (
                  <Table.Tr key={week.start}>
                    <Table.Td>{`${weekLabel(week.start)}${week.complete ? "" : " (so far)"}`}</Table.Td>
                    <Table.Td>{week.messages}</Table.Td>
                    <Table.Td>{count?.cases ?? NO_COUNT}</Table.Td>
                    <Table.Td>
                      {count?.per_100_messages?.toFixed(RATE_DIGITS) ?? missingRateText(count?.cases ?? null)}
                    </Table.Td>
                  </Table.Tr>
                );
              })}
            </Table.Tbody>
          </Table>
        </details>
      )}
    </Stack>
  );
};
