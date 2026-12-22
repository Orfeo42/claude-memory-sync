import { Stack } from "@mantine/core";
import { useState } from "react";
import type { JSX } from "react";
import { getSettings } from "../../api";
import type { Param, Settings } from "../../types";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { PageHeader } from "../../ui/PageHeader";
import { useLoad } from "../../ui/useLoad";
import { ClaudeTokenCard } from "./ClaudeTokenCard";
import { SettingsSection } from "./SettingsSection";

const GeneralSettings = ({ settings }: { settings: Settings }): JSX.Element => {
  const [params, setParams] = useState(settings.params);
  const sections = [...new Set(params.map((param) => param.section))];

  const replace = (saved: Param): void => {
    setParams((current) => current.map((param) => (param.key === saved.key ? saved : param)));
  };

  return (
    <Stack gap="lg">
      {sections.map((section) => (
        <SettingsSection
          key={section}
          title={section}
          params={params.filter((param) => param.section === section)}
          onSaved={replace}
        />
      ))}
      <ClaudeTokenCard initial={settings.token} />
    </Stack>
  );
};

export const GeneralPage = (): JSX.Element => {
  const settings = useLoad(getSettings, []);

  return (
    <>
      <PageHeader title="General" description="How the server works on your knowledge." />
      {settings.status === "loading" ? <Loading /> : null}
      {settings.status === "error" ? (
        <ErrorState message={settings.message} onRetry={settings.retry} />
      ) : null}
      {settings.status === "ready" ? <GeneralSettings settings={settings.data} /> : null}
    </>
  );
};
