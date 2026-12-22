import type { JSX } from "react";
import { PromptsPage as PromptViews } from "../../PromptsPage";

type Props = {
  name: string | null;
};

export const PromptsPage = ({ name }: Props): JSX.Element => (
  <div className="legacy">
    <PromptViews name={name} />
  </div>
);
