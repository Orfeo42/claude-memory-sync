import { MantineProvider } from "@mantine/core";
import { render } from "@testing-library/react";
import type { RenderResult } from "@testing-library/react";
import type { ReactNode } from "react";
import { cssVariablesResolver, theme } from "../theme";

export const testRender = (ui: ReactNode): RenderResult =>
  render(ui, {
    wrapper: ({ children }) => (
      <MantineProvider theme={theme} cssVariablesResolver={cssVariablesResolver} env="test">
        {children}
      </MantineProvider>
    ),
  });
