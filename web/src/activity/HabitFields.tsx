import { Textarea, TextInput } from "@mantine/core";
import type { JSX } from "react";
import type { HabitDraft } from "./habitDraft";

const INSTEAD_MAX_LENGTH = 2000;

type Props = {
  draft: HabitDraft;
  onChange: (draft: HabitDraft) => void;
};

export const HabitFields = ({ draft, onChange }: Props): JSX.Element => (
  <>
    <TextInput
      label="Name"
      value={draft.name}
      onChange={(event) => {
        onChange({ ...draft, name: event.currentTarget.value });
      }}
    />
    <Textarea
      label="Definition"
      autosize
      minRows={3}
      value={draft.definition}
      onChange={(event) => {
        onChange({ ...draft, definition: event.currentTarget.value });
      }}
    />
    <Textarea
      label="What to do instead"
      autosize
      minRows={3}
      maxLength={INSTEAD_MAX_LENGTH}
      value={draft.instead}
      onChange={(event) => {
        onChange({ ...draft, instead: event.currentTarget.value });
      }}
    />
    <Textarea
      label="Signs"
      description="One per line."
      autosize
      minRows={3}
      value={draft.signs}
      onChange={(event) => {
        onChange({ ...draft, signs: event.currentTarget.value });
      }}
    />
    <Textarea
      label="Not this"
      description="One per line."
      autosize
      minRows={3}
      value={draft.notThis}
      onChange={(event) => {
        onChange({ ...draft, notThis: event.currentTarget.value });
      }}
    />
  </>
);
