import { NativeSelect, Switch, TextInput, Textarea } from "@mantine/core";
import type { JSX } from "react";
import { MODELS } from "../../types";
import type { Param } from "../../types";
import { keyInWords } from "../../ui/names";

const MODEL_OPTIONS = MODELS.map((model) => ({ value: model, label: keyInWords(model) }));
const SHORT_WIDTH = "14rem";
const MIN_ROWS = 4;
const MAX_ROWS = 14;

type Props = {
  param: Param;
  id: string;
  describedBy: string;
  value: string;
  invalid: boolean;
  disabled: boolean;
  onChange: (value: string) => void;
};

export const ParamControl = ({
  param,
  id,
  describedBy,
  value,
  invalid,
  disabled,
  onChange,
}: Props): JSX.Element => {
  switch (param.kind) {
    case "model":
      return (
        <NativeSelect
          id={id}
          aria-describedby={describedBy}
          maw={SHORT_WIDTH}
          data={MODEL_OPTIONS}
          value={value}
          error={invalid}
          disabled={disabled}
          onChange={(event) => {
            onChange(event.target.value);
          }}
        />
      );
    case "bool":
      return (
        <Switch
          id={id}
          aria-describedby={describedBy}
          size="md"
          label={value === "true" ? "On" : "Off"}
          checked={value === "true"}
          error={invalid}
          disabled={disabled}
          onChange={(event) => {
            onChange(event.target.checked ? "true" : "false");
          }}
        />
      );
    case "lines":
      return (
        <Textarea
          id={id}
          aria-describedby={describedBy}
          autosize
          minRows={MIN_ROWS}
          maxRows={MAX_ROWS}
          spellCheck={false}
          styles={{ input: { fontFamily: "var(--mantine-font-family-monospace)" } }}
          value={value}
          error={invalid}
          disabled={disabled}
          onChange={(event) => {
            onChange(event.target.value);
          }}
        />
      );
    case "int":
    case "url":
      return (
        <TextInput
          id={id}
          aria-describedby={describedBy}
          type={param.kind === "int" ? "number" : "url"}
          maw={param.kind === "int" ? SHORT_WIDTH : undefined}
          placeholder={param.kind === "url" ? "https://" : undefined}
          value={value}
          error={invalid}
          disabled={disabled}
          onChange={(event) => {
            onChange(event.target.value);
          }}
        />
      );
  }
};
