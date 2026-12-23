import { Combobox, Text, TextInput, useCombobox } from "@mantine/core";
import { useDebouncedValue } from "@mantine/hooks";
import { IconSearch } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { searchGraph } from "../../api";
import { useLoad } from "../../ui/useLoad";
import { projectLabel } from "../../ui/names";
import { KIND_LABELS } from "./labels";

const DEBOUNCE_MS = 250;
const RESULT_LIMIT = 10;

type Props = {
  onPick: (id: string) => void;
};

export const NetworkSearch = ({ onPick }: Props): JSX.Element => {
  const [text, setText] = useState("");
  const [query] = useDebouncedValue(text.trim(), DEBOUNCE_MS);
  const combobox = useCombobox();
  const results = useLoad(
    async (signal) =>
      query === ""
        ? null
        : searchGraph({ text: query, limit: RESULT_LIMIT, sort: "connections" }, signal),
    [query],
  );
  const found = results.status === "ready" ? results.data : null;

  return (
    <Combobox
      store={combobox}
      onOptionSubmit={(id) => {
        onPick(id);
        setText("");
        combobox.closeDropdown();
      }}
    >
      <Combobox.Target>
        <TextInput
          type="search"
          aria-label="Search the network"
          placeholder="Search notes and topics"
          leftSection={<IconSearch size={18} aria-hidden />}
          value={text}
          onChange={(event) => {
            setText(event.currentTarget.value);
            combobox.openDropdown();
            combobox.resetSelectedOption();
          }}
          onFocus={() => {
            combobox.openDropdown();
          }}
          onBlur={() => {
            combobox.closeDropdown();
          }}
          w={{ base: "100%", xs: 300 }}
        />
      </Combobox.Target>
      <Combobox.Dropdown hidden={text.trim() === ""} mah={360} style={{ overflowY: "auto" }}>
        <Combobox.Options>
          {results.status === "error" && <Combobox.Empty>{results.message}</Combobox.Empty>}
          {found !== null && found.nodes.length === 0 && <Combobox.Empty>No matches</Combobox.Empty>}
          {found?.nodes.map((node) => (
            <Combobox.Option key={node.id} value={node.id}>
              <Text>{node.name}</Text>
              <Text size="sm" c="dimmed">
                {node.kind === "topic"
                  ? KIND_LABELS.topic
                  : `${KIND_LABELS[node.kind]} · ${projectLabel(node.project)}`}
              </Text>
            </Combobox.Option>
          ))}
        </Combobox.Options>
      </Combobox.Dropdown>
    </Combobox>
  );
};
