import { Anchor, Stack } from "@mantine/core";
import type { JSX } from "react";
import { getPrompt } from "../../api";
import { hrefFor } from "../../route";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { flowName } from "../../ui/names";
import { useLoad } from "../../ui/useLoad";
import { PromptWorkspace } from "./PromptWorkspace";

export const PromptEditor = ({ name }: { name: string }): JSX.Element => {
  const prompt = useLoad((signal) => getPrompt(name, signal), [name]);
  const flow = prompt.status === "ready" ? prompt.data.flow : null;

  return (
    <Stack gap="md">
      <Anchor href={hrefFor({ section: "settings", page: "flows", flow })}>
        {flow === null ? "Back to flows" : `Back to ${flowName(flow)}`}
      </Anchor>
      {prompt.status === "loading" ? <Loading /> : null}
      {prompt.status === "error" ? (
        <ErrorState message={prompt.message} onRetry={prompt.retry} />
      ) : null}
      {prompt.status === "ready" ? <PromptWorkspace initial={prompt.data} /> : null}
    </Stack>
  );
};
