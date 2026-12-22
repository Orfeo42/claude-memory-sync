const SECOND_MS = 1000;
const SECONDS_PER_MINUTE = 60;
const MINUTES_PER_HOUR = 60;

export type DayGroup = {
  label: string;
  start: number;
  end: number;
};

export const formatDuration = (
  startedAt: string,
  finishedAt: string | null | undefined,
): string => {
  if (finishedAt === null || finishedAt === undefined) {
    return "still running";
  }
  const elapsed = new Date(finishedAt).getTime() - new Date(startedAt).getTime();
  if (elapsed < SECOND_MS) {
    return "under 1 s";
  }
  const seconds = Math.round(elapsed / SECOND_MS);
  if (seconds < SECONDS_PER_MINUTE) {
    return `${String(seconds)} s`;
  }
  const minutes = Math.floor(seconds / SECONDS_PER_MINUTE);
  if (minutes < MINUTES_PER_HOUR) {
    return `${String(minutes)} min ${String(seconds % SECONDS_PER_MINUTE)} s`;
  }
  const hours = Math.floor(minutes / MINUTES_PER_HOUR);
  return `${String(hours)} h ${String(minutes % MINUTES_PER_HOUR)} min`;
};

export const formatClock = (iso: string): string =>
  new Date(iso).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });

const dayLabel = (date: Date, today: Date): string => {
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (date.toDateString() === today.toDateString()) {
    return "Today";
  }
  if (date.toDateString() === yesterday.toDateString()) {
    return "Yesterday";
  }
  return date.toLocaleDateString("en-GB", {
    weekday: "long",
    day: "numeric",
    month: "long",
    ...(date.getFullYear() === today.getFullYear() ? {} : { year: "numeric" }),
  });
};

export const groupByDay = (times: readonly string[]): DayGroup[] => {
  const today = new Date();
  const groups: DayGroup[] = [];
  times.forEach((time, index) => {
    const label = dayLabel(new Date(time), today);
    const last = groups.at(-1);
    if (last?.label === label) {
      last.end = index + 1;
    } else {
      groups.push({ label, start: index, end: index + 1 });
    }
  });
  return groups;
};
