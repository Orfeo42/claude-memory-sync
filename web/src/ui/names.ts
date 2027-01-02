type FlowText = {
  name: string;
  description: string;
};

export const LIBRARY_FLOW = "library";

const HOME_KEY = "HOME";
const HOME_PREFIX = "HOME-";
const GLOBAL_KEY = "/global";

const FLOWS: Partial<Record<string, FlowText>> = {
  intake: { name: "Intake", description: "Takes in what the machines send and keeps what is new." },
  dream: {
    name: "Dream",
    description: "Reviews the notes: merges, moves and archives them, and proposes changes.",
  },
  "proposal-apply": {
    name: "Apply proposals",
    description: "Writes approved proposals into the knowledge base.",
  },
  lessons: {
    name: "Lessons",
    description: "Reads new work sessions and saves lasting lessons as notes.",
  },
  habits: {
    name: "Habits",
    description: "Counts how often the assistant repeats each bad habit, from the messages that correct it.",
  },
  "habits-review": {
    name: "Habit review",
    description: "Twice a month, looks for missing habits and unclear definitions, and suggests changes in the Inbox.",
  },
  "daily-synth": { name: "Daily synthesis", description: "" },
  taskmine: { name: "Task mining", description: "" },
  [LIBRARY_FLOW]: { name: "Library edit", description: "" },
};

export const keyInWords = (key: string): string => {
  const words = key.replaceAll("-", " ").replaceAll("_", " ");
  return `${words.charAt(0).toUpperCase()}${words.slice(1)}`;
};

export const flowName = (flow: string): string => FLOWS[flow]?.name ?? keyInWords(flow);

export const flowDescription = (flow: string): string => FLOWS[flow]?.description ?? "";

export const projectLabel = (project: string): string => {
  if (project === "" || project === GLOBAL_KEY) {
    return "Global";
  }
  if (project === HOME_KEY) {
    return "Home";
  }
  return project.startsWith(HOME_PREFIX) ? project.slice(HOME_PREFIX.length) : project;
};
