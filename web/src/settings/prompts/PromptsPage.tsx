import type { JSX } from "react";
import { PromptEditor } from "./PromptEditor";
import { PromptList } from "./PromptList";

type Props = {
  name: string | null;
};

export const PromptsPage = ({ name }: Props): JSX.Element =>
  name === null ? <PromptList /> : <PromptEditor key={name} name={name} />;
