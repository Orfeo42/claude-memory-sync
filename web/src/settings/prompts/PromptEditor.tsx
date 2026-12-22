import { Anchor, Stack } from "@mantine/core";
import type { JSX } from "react";
import { getPrompt } from "../../api";
import { hrefFor } from "../../route";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { useLoad } from "../../ui/useLoad";
import { PromptWorkspace } from "./PromptWorkspace";

export const PromptEditor = ({ name }: { name: string }): JSX.Element => {
  const prompt = useLoad((signal) => getPrompt(name, signal), [name]);

  return (
    <Stack gap="md">
      <Anchor href={hrefFor({ section: "settings", page: "prompts", name: null })}>
        Back to prompts
      </Anchor>
      {prompt.status === "loading" ? <Loading /> : null}
      {prompt.status === "error" ? (
        <ErrorState message={prompt.message} onRetry={prompt.retry} />
      ) : null}
      {prompt.status === "ready" ? <PromptWorkspace initial={prompt.data} /> : null}
    </Stack>
  );
};
