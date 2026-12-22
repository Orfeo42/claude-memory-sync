import {
  IconActivity,
  IconBooks,
  IconInbox,
  IconLayoutDashboard,
  IconSettings,
} from "@tabler/icons-react";
import type { Icon } from "@tabler/icons-react";
import type { Route, Section } from "../route";

type SectionLink = {
  section: Section;
  label: string;
  icon: Icon;
  route: Route;
};

export const SECTION_LINKS: readonly SectionLink[] = [
  { section: "overview", label: "Overview", icon: IconLayoutDashboard, route: { section: "overview" } },
  { section: "inbox", label: "Inbox", icon: IconInbox, route: { section: "inbox", id: null } },
  {
    section: "knowledge",
    label: "Knowledge",
    icon: IconBooks,
    route: { section: "knowledge", page: "files", path: null },
  },
  { section: "activity", label: "Activity", icon: IconActivity, route: { section: "activity", id: null } },
  {
    section: "settings",
    label: "Settings",
    icon: IconSettings,
    route: { section: "settings", page: "general" },
  },
];

type SubLink = {
  page: string;
  label: string;
  route: Route;
};

export const KNOWLEDGE_LINKS: readonly SubLink[] = [
  { page: "files", label: "Files", route: { section: "knowledge", page: "files", path: null } },
  { page: "network", label: "Network", route: { section: "knowledge", page: "network", id: null } },
  { page: "insights", label: "Insights", route: { section: "knowledge", page: "insights" } },
  { page: "cost", label: "Cost", route: { section: "knowledge", page: "cost" } },
];

export const SETTINGS_LINKS: readonly SubLink[] = [
  { page: "general", label: "General", route: { section: "settings", page: "general" } },
  { page: "schedules", label: "Schedules", route: { section: "settings", page: "schedules" } },
  { page: "machines", label: "Machines", route: { section: "settings", page: "machines" } },
  { page: "prompts", label: "Prompts", route: { section: "settings", page: "prompts", name: null } },
];
