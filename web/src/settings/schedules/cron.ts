const MINUTES_PER_HOUR = 60;
const HOURS_PER_DAY = 24;
const MAX_LISTED_MINUTES = 3;
const FIELD_COUNT = 5;

const WEEKDAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

const MONTHS = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
];

const NUMBER = /^\d+$/;
const STEP = /^\*\/(\d+)$/;

const numberIn = (field: string, min: number, max: number): number | null => {
  if (!NUMBER.test(field)) {
    return null;
  }
  const value = Number(field);
  return value >= min && value <= max ? value : null;
};

const stepIn = (field: string, size: number): number | null => {
  const step = STEP.exec(field)?.[1];
  return step === undefined ? null : numberIn(step, 1, size - 1);
};

const joinWords = (items: readonly number[]): string =>
  items.length === 1
    ? items.join("")
    : `${items.slice(0, -1).join(", ")} and ${items.slice(-1).join("")}`;

const everyMinutes = (step: number): string => {
  if (step === 1) {
    return "Every minute";
  }
  if (MINUTES_PER_HOUR % step === 0) {
    return `Every ${String(step)} minutes`;
  }
  const marks = Array.from(
    { length: Math.ceil(MINUTES_PER_HOUR / step) },
    (_, index) => index * step,
  );
  return marks.length <= MAX_LISTED_MINUTES
    ? `Every hour at minutes ${joinWords(marks)}`
    : `Every ${String(step)} minutes, starting again each hour`;
};

const clock = (hour: number, minute: number): string =>
  `${String(hour).padStart(2, "0")}:${String(minute).padStart(2, "0")}`;

export const describeCron = (expression: string): string => {
  const fields = expression.trim().split(/\s+/);
  if (fields.length !== FIELD_COUNT) {
    return expression;
  }
  const [minuteField = "", hourField = "", dayField = "", monthField = "", weekdayField = ""] =
    fields;
  const anyDate = dayField === "*" && monthField === "*" && weekdayField === "*";

  if (hourField === "*" && anyDate) {
    if (minuteField === "*") {
      return "Every minute";
    }
    const step = stepIn(minuteField, MINUTES_PER_HOUR);
    if (step !== null) {
      return everyMinutes(step);
    }
  }

  const minute = numberIn(minuteField, 0, MINUTES_PER_HOUR - 1);
  if (minute === null) {
    return expression;
  }
  const past = minute === 0 ? "" : ` at minute ${String(minute)}`;

  if (anyDate) {
    if (hourField === "*") {
      return `Every hour${past}`;
    }
    const step = stepIn(hourField, HOURS_PER_DAY);
    if (step !== null && HOURS_PER_DAY % step === 0) {
      return step === 1 ? `Every hour${past}` : `Every ${String(step)} hours${past}`;
    }
  }

  const hour = numberIn(hourField, 0, HOURS_PER_DAY - 1);
  if (hour === null) {
    return expression;
  }
  const at = clock(hour, minute);
  if (anyDate) {
    return `Every day at ${at}`;
  }

  if (dayField === "*" && monthField === "*") {
    const weekday = numberIn(weekdayField, 0, WEEKDAYS.length - 1);
    return weekday === null ? expression : `Every ${WEEKDAYS[weekday] ?? ""} at ${at}`;
  }

  const day = numberIn(dayField, 1, 31);
  if (day === null || weekdayField !== "*") {
    return expression;
  }
  if (monthField === "*") {
    return `Every month on day ${String(day)} at ${at}`;
  }
  const month = numberIn(monthField, 1, MONTHS.length);
  return month === null
    ? expression
    : `Once a year on ${String(day)} ${MONTHS[month - 1] ?? ""} at ${at}`;
};
