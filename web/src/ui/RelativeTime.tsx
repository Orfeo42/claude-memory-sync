import { Text, Tooltip } from "@mantine/core";
import { useSyncExternalStore } from "react";
import type { JSX } from "react";
import { formatTime } from "../format";

const TICK_MS = 10_000;
const MINUTE_MS = 60_000;

const UNITS: readonly { unit: Intl.RelativeTimeFormatUnit; ms: number }[] = [
  { unit: "year", ms: 31_536_000_000 },
  { unit: "month", ms: 2_592_000_000 },
  { unit: "week", ms: 604_800_000 },
  { unit: "day", ms: 86_400_000 },
  { unit: "hour", ms: 3_600_000 },
  { unit: "minute", ms: MINUTE_MS },
];

const FORMAT = new Intl.RelativeTimeFormat("en", { numeric: "auto" });

const subscribe = (onTick: () => void): (() => void) => {
  const timer = window.setInterval(onTick, TICK_MS);
  return () => {
    window.clearInterval(timer);
  };
};

const currentTick = (): number => Math.floor(Date.now() / TICK_MS) * TICK_MS;

type Props = {
  value: string | null | undefined;
};

export const RelativeTime = ({ value }: Props): JSX.Element => {
  const now = useSyncExternalStore(subscribe, currentTick);

  if (value === null || value === undefined || value === "") {
    return <>{formatTime(value)}</>;
  }

  const delta = new Date(value).getTime() - now;
  const match = UNITS.find(({ ms }) => Math.abs(delta) >= ms);
  const label =
    match === undefined
      ? FORMAT.format(0, "second")
      : FORMAT.format(Math.round(delta / match.ms), match.unit);

  return (
    <Tooltip label={formatTime(value)} events={{ hover: true, focus: true, touch: true }}>
      <Text component="time" inherit span dateTime={value} tabIndex={0}>
        {label}
      </Text>
    </Tooltip>
  );
};
