import {
  Box,
  Button,
  Grid,
  Spoiler,
  Stack,
  Tabs,
  Text,
} from "@mantine/core";
import { useEffect, useState } from "react";
import type { JSX } from "react";
import { getLibrary } from "../../api";
import { hrefFor } from "../../route";
import { hasDraft } from "../../session";
import { BackLink } from "../../ui/BackLink";
import { isLibraryContent } from "../../types";
import type { LibraryContent } from "../../types";
import { DiscardModal } from "../../ui/DiscardModal";
import { ErrorState } from "../../ui/ErrorState";
import { LeaveGuard } from "../../ui/LeaveGuard";
import { Loading } from "../../ui/Loading";
import { PageHeader } from "../../ui/PageHeader";
import { ReloadAlert } from "../../ui/ReloadAlert";
import { useLoad } from "../../ui/useLoad";
import { useSessionDraft } from "../../ui/useSessionDraft";
import { FileContent } from "./FileContent";
import { FileDetails } from "./FileDetails";
import { FileEditor } from "./FileEditor";
import { FileLinks } from "./FileLinks";
import { ImproveChat } from "./ImproveChat";
import { fileName } from "./labels";
import { loadFile } from "./loadFile";

const THREE_LINES_HEIGHT = 75;

type Draft = {
  base: LibraryContent;
  text: string;
};

type Props = {
  path: string;
  onSaved: () => void;
};

export const FileView = ({ path, onSaved }: Props): JSX.Element => {
  const [draft, setDraft] = useState<Draft | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [tab, setTab] = useState<string | null>(() =>
    hasDraft(`chat:${path}`) ? "improve" : "content",
  );
  const loaded = useLoad((signal) => loadFile(path, signal), [path]);
  const library = useLoad(getLibrary, [path]);

  useEffect(() => {
    document.documentElement.scrollTop = 0;
  }, []);

  useSessionDraft(
    `file:${path}`,
    draft !== null && draft.text !== draft.base.content ? draft : undefined,
    (stored) => {
      if (
        typeof stored === "object" &&
        stored !== null &&
        "base" in stored &&
        "text" in stored &&
        isLibraryContent(stored.base) &&
        typeof stored.text === "string"
      ) {
        setDraft({ base: stored.base, text: stored.text });
        setTab("content");
      }
    },
    loaded.status === "ready" && loaded.data.file !== null,
  );

  const back = (
    <Box mb="sm">
      <BackLink
        href={hrefFor({ section: "knowledge", page: "files", path: null })}
        label="Back to files"
      />
    </Box>
  );

  if (loaded.status !== "ready") {
    return (
      <Stack align="stretch">
        {back}
        {loaded.status === "loading" ? (
          <Loading />
        ) : (
          <ErrorState message={loaded.message} onRetry={loaded.retry} />
        )}
      </Stack>
    );
  }

  const { content, file, detail } = loaded.data;
  const unsaved = draft !== null && draft.text !== draft.base.content;
  const closeEditor = (): void => {
    setDraft(null);
  };
  const entry =
    library.status === "ready" ? library.data.files.find((item) => item.path === path) : undefined;
  const reload = (): void => {
    loaded.reload();
    if (library.status === "ready") {
      library.reload();
    }
  };
  const libraryError = library.status === "ready" ? library.reloadError : null;
  const saved = (): void => {
    reload();
    onSaved();
  };

  return (
    <article>
      <LeaveGuard unsaved={unsaved} />
      {back}
      <ReloadAlert error={loaded.reloadError ?? libraryError} onRetry={reload} />
      <PageHeader
        title={detail?.node.name ?? entry?.name ?? fileName(path)}
        actions={
          <>
            {detail === null ? null : (
              <Button
                component="a"
                variant="default"
                href={hrefFor({ section: "knowledge", page: "network", id: path })}
              >
                Show in network
              </Button>
            )}
            {file === null || draft !== null ? null : (
              <Button
                onClick={() => {
                  setTab("content");
                  setDraft({ base: file, text: file.content });
                }}
              >
                Edit
              </Button>
            )}
          </>
        }
      />
      {detail === null || detail.node.description === "" ? null : (
        <Box maw="90ch" mb="xl">
          <Spoiler maxHeight={THREE_LINES_HEIGHT} showLabel="Show more" hideLabel="Show less">
            <Text c="dimmed">{detail.node.description}</Text>
          </Spoiler>
        </Box>
      )}
      <FileDetails path={path} node={detail?.node} entry={entry} />
      {library.status === "error" ? (
        <Text c="var(--mantine-color-error)" mb="md" role="alert">
          {`Loading details failed: ${library.message}`}
        </Text>
      ) : null}
      <Grid gap="xl">
        <Grid.Col span={{ base: 12, lg: 8 }}>
          <Tabs value={tab} onChange={setTab} keepMountedMode="display-none">
            {file === null ? null : (
              <Tabs.List mb="md">
                <Tabs.Tab value="content">Content</Tabs.Tab>
                <Tabs.Tab value="improve">Improve with chat</Tabs.Tab>
              </Tabs.List>
            )}
            <Tabs.Panel value="content">
              {draft !== null ? (
                <FileEditor
                  base={draft.base}
                  text={draft.text}
                  onTextChange={(text) => {
                    setDraft({ base: draft.base, text });
                  }}
                  onCancel={() => {
                    if (unsaved) {
                      setConfirming(true);
                    } else {
                      closeEditor();
                    }
                  }}
                  onClose={closeEditor}
                  onSaved={saved}
                  onReload={reload}
                />
              ) : (
                <FileContent path={path} content={content} />
              )}
            </Tabs.Panel>
            {file === null ? null : (
              <Tabs.Panel value="improve">
                <ImproveChat path={path} onSaved={saved} onReload={reload} />
              </Tabs.Panel>
            )}
          </Tabs>
        </Grid.Col>
        <Grid.Col span={{ base: 12, lg: 4 }}>
          <FileLinks detail={detail} siblings={file?.siblings ?? []} />
        </Grid.Col>
      </Grid>
      {confirming ? (
        <DiscardModal
          onKeep={() => {
            setConfirming(false);
          }}
          onDiscard={() => {
            setConfirming(false);
            closeEditor();
          }}
        />
      ) : null}
    </article>
  );
};
