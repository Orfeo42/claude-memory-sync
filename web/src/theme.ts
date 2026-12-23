import {
  Badge,
  DEFAULT_THEME,
  Input,
  InputWrapper,
  NavLink,
  Tabs,
  createTheme,
} from "@mantine/core";
import type { CSSVariablesResolver, MantineThemeOverride } from "@mantine/core";

const PRIMARY_SHADE = 8;
const FIELD_SIZE = "md";

export const theme: MantineThemeOverride = createTheme({
  primaryColor: "indigo",
  primaryShade: PRIMARY_SHADE,
  defaultRadius: "md",
  fontSizes: {
    xs: "0.875rem",
    sm: "0.875rem",
    md: "1rem",
    lg: "1.125rem",
    xl: "1.25rem",
  },
  headings: {
    sizes: {
      h1: { fontSize: "1.75rem" },
      h2: { fontSize: "1.5rem" },
      h3: { fontSize: "1.25rem" },
      h4: { fontSize: "1.125rem" },
      h5: { fontSize: "1rem" },
      h6: { fontSize: "0.875rem" },
    },
  },
  components: {
    Badge: Badge.extend({
      vars: () => ({
        root: {
          "--badge-fz": "var(--mantine-font-size-sm)",
          "--badge-height": "1.625rem",
        },
      }),
      styles: { root: { textTransform: "none" } },
    }),
    NavLink: NavLink.extend({
      styles: { label: { fontSize: "var(--mantine-font-size-md)" } },
    }),
    Input: Input.extend({ defaultProps: { size: FIELD_SIZE } }),
    InputWrapper: InputWrapper.extend({ defaultProps: { size: FIELD_SIZE } }),
    Tabs: Tabs.extend({ defaultProps: { keepMountedMode: "display-none" } }),
  },
});

export const cssVariablesResolver: CSSVariablesResolver = () => ({
  variables: {},
  light: {
    "--mantine-color-dimmed": DEFAULT_THEME.colors.gray[7],
    "--mantine-color-placeholder": DEFAULT_THEME.colors.gray[7],
    "--mantine-color-error": DEFAULT_THEME.colors.red[9],
  },
  dark: {
    "--mantine-color-dimmed": DEFAULT_THEME.colors.dark[1],
    "--mantine-color-placeholder": DEFAULT_THEME.colors.dark[1],
    "--mantine-color-error": DEFAULT_THEME.colors.red[5],
  },
});
