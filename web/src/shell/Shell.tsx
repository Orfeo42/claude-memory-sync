import { AppShell, Burger, Group, NavLink, Title } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import type { JSX, ReactNode } from "react";
import { hrefFor } from "../route";
import type { Route } from "../route";
import { ColorSchemeControl } from "./ColorSchemeControl";
import { SECTION_LINKS } from "./sections";
import { SectionTabs } from "./SectionTabs";

const HEADER_HEIGHT = 56;
const NAVBAR_WIDTH = 240;
const ICON_SIZE = 20;

type Props = {
  route: Route;
  children: ReactNode;
};

export const Shell = ({ route, children }: Props): JSX.Element => {
  const [opened, { toggle, close }] = useDisclosure(false);

  return (
    <AppShell
      header={{ height: HEADER_HEIGHT }}
      navbar={{ width: NAVBAR_WIDTH, breakpoint: "sm", collapsed: { mobile: !opened } }}
      padding="lg"
    >
      <AppShell.Header>
        <Group h="100%" px="md" gap="sm">
          <Burger
            opened={opened}
            onClick={toggle}
            hiddenFrom="sm"
            aria-label="Toggle navigation"
            aria-expanded={opened}
          />
          <Title order={1} size="h3">
            Memory
          </Title>
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p="sm" aria-label="Sections">
        <AppShell.Section grow>
          {SECTION_LINKS.map((link) => (
            <NavLink
              key={link.section}
              href={hrefFor(link.route)}
              label={link.label}
              leftSection={<link.icon size={ICON_SIZE} aria-hidden />}
              active={route.section === link.section}
              aria-current={route.section === link.section ? "page" : undefined}
              onClick={close}
            />
          ))}
        </AppShell.Section>
        <AppShell.Section>
          <ColorSchemeControl />
        </AppShell.Section>
      </AppShell.Navbar>
      <AppShell.Main>
        <SectionTabs route={route}>{children}</SectionTabs>
      </AppShell.Main>
    </AppShell>
  );
};
