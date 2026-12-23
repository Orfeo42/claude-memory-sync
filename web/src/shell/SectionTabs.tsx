import { Tabs } from "@mantine/core";
import type { JSX, ReactNode } from "react";
import { hrefFor } from "../route";
import type { Route } from "../route";
import { KNOWLEDGE_LINKS, SETTINGS_LINKS } from "./sections";

type Props = {
  route: Route;
  children: ReactNode;
};

export const SectionTabs = ({ route, children }: Props): JSX.Element => {
  if (route.section !== "knowledge" && route.section !== "settings") {
    return <>{children}</>;
  }
  const links = route.section === "knowledge" ? KNOWLEDGE_LINKS : SETTINGS_LINKS;
  const active = route.page === "prompts" ? "flows" : route.page;

  return (
    <Tabs value={active} activateTabWithKeyboard={false}>
      <Tabs.List mb="lg">
        {links.map((link) => (
          <Tabs.Tab
            key={link.page}
            value={link.page}
            renderRoot={(props) => <a {...props} href={hrefFor(link.route)} />}
          >
            {link.label}
          </Tabs.Tab>
        ))}
      </Tabs.List>
      <Tabs.Panel value={active}>{children}</Tabs.Panel>
    </Tabs>
  );
};
