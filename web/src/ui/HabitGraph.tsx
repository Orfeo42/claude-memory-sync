import { LineChart } from "@mantine/charts";
import { Paper, Stack, Text, VisuallyHidden } from "@mantine/core";
import type { JSX } from "react";
import type { HabitWeek } from "../types";
import { casesText, habitPoints, type HabitPoint } from "./habitWeeks";

const MIN_RATED_WEEKS = 2;
const RATE_DIGITS = 1;
const LOWEST_SCALE = 1;
const LINE_WIDTH = 2;
const DOT_RADIUS = 4;
const HEIGHT = 48;
const DOT_MARGIN = DOT_RADIUS + LINE_WIDTH;
const LINE_COLOR = "var(--mantine-primary-color-light-color)";
const TOO_FEW = "too few messages";
const NOT_COUNTED = "not counted yet";

const rateText = ({ rate, cases }: HabitPoint, unit = ""): string => {
  if (rate !== null) {
    return `${rate.toFixed(RATE_DIGITS)}${unit}`;
  }
  return cases === null ? NOT_COUNTED : TOO_FEW;
};

type Props = {
  habitId: string;
  weeks: readonly HabitWeek[];
  yMax: number;
};

export const HabitGraph = ({ habitId, weeks, yMax }: Props): JSX.Element | null => {
  const points = habitPoints(weeks, habitId);
  if (points.filter((point) => point.rate !== null).length < MIN_RATED_WEEKS) {
    return null;
  }

  return (
    <Stack gap="sm">
      <div aria-hidden>
        <LineChart
          h={HEIGHT}
          data={points}
          dataKey="week"
          series={[{ name: "rate", color: LINE_COLOR }]}
          curveType="linear"
          connectNulls={false}
          strokeWidth={LINE_WIDTH}
          dotProps={{ r: DOT_RADIUS }}
          withXAxis={false}
          withYAxis={false}
          gridAxis="none"
          textColor="var(--mantine-color-text)"
          accessibilityLayer={false}
          yAxisProps={{ domain: [0, Math.max(LOWEST_SCALE, Math.ceil(yMax))] }}
          lineChartProps={{
            margin: { top: DOT_MARGIN, right: DOT_MARGIN, bottom: DOT_MARGIN, left: DOT_MARGIN },
          }}
          tooltipProps={{
            filterNull: false,
            content: ({ label }) => {
              const point = points.find((item) => item.week === label);
              return point === undefined ? null : (
                <Paper withBorder p="xs" shadow="sm">
                  <Text size="sm" fw={600}>
                    Week of {point.week}
                  </Text>
                  <Text size="sm">{rateText(point, " per 100 messages")}</Text>
                  {point.cases !== null && <Text size="sm">{casesText(point.cases)}</Text>}
                </Paper>
              );
            },
          }}
        />
      </div>
      <VisuallyHidden>
        {`Corrections per 100 messages: ${points
          .map((point) => {
            const cases = point.cases === null ? "" : `, ${casesText(point.cases)}`;
            return `week of ${point.week}: ${rateText(point)}${cases}`;
          })
          .join("; ")}`}
      </VisuallyHidden>
    </Stack>
  );
};
