import { Accordion, Button, Code, Stack, Text } from "@mantine/core";
import type { JSX } from "react";
import type { PromptVersion } from "../../types";
import { ConfirmButton } from "../../ui/ConfirmButton";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { RelativeTime } from "../../ui/RelativeTime";
import type { LoadState } from "../../ui/useLoad";

type Props = {
  history: LoadState<PromptVersion[]>;
  dirty: boolean;
  onRestore: (content: string) => void;
};

export const PromptHistory = ({ history, dirty, onRestore }: Props): JSX.Element => {
  if (history.status === "loading") {
    return <Loading />;
  }
  if (history.status === "error") {
    return <ErrorState message={history.message} onRetry={history.retry} />;
  }
  if (history.data.length === 0) {
    return <Text>No history yet. Every save and reset is listed here.</Text>;
  }

  return (
    <Accordion variant="contained">
      {history.data.map((version) => {
        const id = `${version.created_at}-${version.created_by}`;
        const content = version.deleted ? null : version.content;
        return (
          <Accordion.Item key={id} value={id}>
            <Accordion.Control>
              <Text fw={600}>{content === null ? "Reset to default" : "Saved"}</Text>
              <Text c="dimmed">
                <RelativeTime value={version.created_at} /> by {version.created_by}
              </Text>
            </Accordion.Control>
            <Accordion.Panel>
              {content === null ? (
                <Text>The default was restored at this point.</Text>
              ) : (
                <Stack gap="sm" align="flex-start">
                  {dirty ? (
                    <ConfirmButton
                      label="Restore into editor"
                      title="Replace your unsaved changes?"
                      message="The text in the editor is replaced by this version."
                      onConfirm={() => {
                        onRestore(content);
                      }}
                    />
                  ) : (
                    <Button
                      variant="default"
                      onClick={() => {
                        onRestore(content);
                      }}
                    >
                      Restore into editor
                    </Button>
                  )}
                  <Code block fz="sm" w="100%" style={{ whiteSpace: "pre-wrap" }}>
                    {content}
                  </Code>
                </Stack>
              )}
            </Accordion.Panel>
          </Accordion.Item>
        );
      })}
    </Accordion>
  );
};
