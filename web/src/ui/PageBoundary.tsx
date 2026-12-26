import { Alert, Button, Stack, Text } from "@mantine/core";
import { IconAlertCircle } from "@tabler/icons-react";
import { Component } from "react";
import type { ReactNode } from "react";
import { checkSession } from "../session";

type Props = {
  resetKey: string;
  children: ReactNode;
};

type State = {
  failed: boolean;
};

export class PageBoundary extends Component<Props, State> {
  override state: State = { failed: false };

  static getDerivedStateFromError(): State {
    return { failed: true };
  }

  override componentDidCatch(): void {
    void checkSession();
  }

  override componentDidUpdate(previous: Props, previousState: State): void {
    if (previousState.failed && this.state.failed && previous.resetKey !== this.props.resetKey) {
      this.setState({ failed: false });
    }
  }

  override render(): ReactNode {
    if (!this.state.failed) {
      return this.props.children;
    }
    return (
      <Alert color="red" title="This page could not be loaded" icon={<IconAlertCircle aria-hidden />}>
        <Stack gap="sm" align="flex-start">
          <Text>Reload to get the current version of the app.</Text>
          <Button
            variant="default"
            onClick={() => {
              window.location.reload();
            }}
          >
            Reload
          </Button>
        </Stack>
      </Alert>
    );
  }
}
