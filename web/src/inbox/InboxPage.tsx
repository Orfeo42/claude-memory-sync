import { Anchor, Button, Group, NativeSelect, Stack } from "@mantine/core";
import { useMediaQuery } from "@mantine/hooks";
import { IconArrowLeft, IconCircleCheck, IconInbox } from "@tabler/icons-react";
import { useEffect, useState } from "react";
import type { JSX } from "react";
import { listProposals } from "../api";
import { hrefFor } from "../route";
import { returnUnanswered } from "../session";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { LeaveGuard } from "../ui/LeaveGuard";
import { PageHeader } from "../ui/PageHeader";
import panes from "../ui/Panes.module.css";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useAutoReload } from "../ui/useAutoReload";
import { useLoad } from "../ui/useLoad";
import { useSessionDraft } from "../ui/useSessionDraft";
import type { Chat, Chats } from "./Discussion";
import { FILTERS } from "./filters";
import type { Filter } from "./filters";
import classes from "./Inbox.module.css";
import { isRunning, POLL_MS } from "./proposal";
import { ProposalList } from "./ProposalList";
import { ProposalView } from "./ProposalView";
import { isChatMessage, MODELS } from "../types";
import type { Model } from "../types";

const NARROW_QUERY = "(max-width: 61.99em)";
const EMPTY_ICON_SIZE = 32;

type Props = {
  id: string | null;
};

const open = (id: string | null): void => {
  window.location.hash = hrefFor({ section: "inbox", id });
};

export const InboxPage = ({ id }: Props): JSX.Element => {
  const [filter, setFilter] = useState<Filter>("open");
  const [chats, setChats] = useState<Chats>({});
  const [model, setModel] = useState<Model>("sonnet");
  const narrow = useMediaQuery(NARROW_QUERY, false, { getInitialValueInEffect: false });
  const list = useLoad(
    (signal) => listProposals(filter === "open" ? undefined : filter, signal),
    [filter],
  );

  useSessionDraft(
    "inbox",
    Object.keys(chats).length > 0 || model !== "sonnet" ? { chats, model } : undefined,
    (stored) => {
      if (typeof stored !== "object" || stored === null || !("chats" in stored && "model" in stored)) {
        return;
      }
      const chosen = MODELS.find((value) => value === stored.model);
      if (chosen === undefined || typeof stored.chats !== "object" || stored.chats === null) {
        return;
      }
      const restored: Record<string, Chat> = {};
      for (const [proposalId, chat] of new Map<string, unknown>(Object.entries(stored.chats))) {
        if (
          typeof chat !== "object" ||
          chat === null ||
          !("messages" in chat) ||
          !Array.isArray(chat.messages) ||
          !chat.messages.every(isChatMessage)
        ) {
          return;
        }
        const returned = "returned" in chat && typeof chat.returned === "string" ? chat.returned : "";
        const { messages, draft } = returnUnanswered(chat.messages, returned);
        restored[proposalId] = { messages, busy: false, returned: draft === "" ? undefined : draft };
      }
      setChats(restored);
      setModel(chosen);
    },
  );

  const proposals = list.status === "ready" ? list.data : [];
  const settled = list.status === "ready" && !list.reloading;
  const showsWaiting = filter === "open" || filter === "pending";
  const first = showsWaiting
    ? (proposals.find((proposal) => proposal.status === "pending") ??
      proposals.find((proposal) => proposal.status === "failed"))
    : proposals[0];
  const preselected = !narrow && id === null && settled ? (first?.id ?? null) : null;

  useEffect(() => {
    if (preselected !== null) {
      window.location.replace(hrefFor({ section: "inbox", id: preselected }));
    }
  }, [preselected]);

  const running = proposals.some(isRunning);
  const reload = list.status === "ready" ? list.reload : null;
  const reloading = list.status === "ready" && list.reloading;

  useAutoReload(running && !reloading ? reload : null, POLL_MS);

  const decided = (decidedId: string): void => {
    setChats((current) =>
      Object.fromEntries(Object.entries(current).filter(([chatId]) => chatId !== decidedId)),
    );
    reload?.();
    const here = [null, decidedId].map((target) => hrefFor({ section: "inbox", id: target }));
    if (!here.includes(window.location.hash)) {
      return;
    }
    const position = proposals.findIndex((proposal) => proposal.id === decidedId);
    const others = [...proposals.slice(position + 1), ...proposals.slice(0, position + 1)];
    const next = others.find(
      (proposal) => proposal.status === "pending" && proposal.id !== decidedId,
    );
    open(next?.id ?? null);
  };

  const changeFilter = (value: string): void => {
    const next = FILTERS.find((option) => option.value === value);
    if (next !== undefined) {
      setFilter(next.value);
      open(null);
    }
  };

  const guard = <LeaveGuard unsaved={Object.keys(chats).length > 0} within="inbox" />;

  const header = (
    <>
      {guard}
      <PageHeader
        title="Inbox"
        description="Changes to your rules, skills, agents and instructions that need your decision."
        actions={
          <Group gap="sm">
            <NativeSelect
              aria-label="Show"
              data={[...FILTERS]}
              value={filter}
              onChange={(event) => {
                changeFilter(event.currentTarget.value);
              }}
            />
            <Button variant="default" size="md" loading={reloading} onClick={() => reload?.()}>
              Refresh
            </Button>
          </Group>
        }
      />
      <ReloadAlert
        error={list.status === "ready" ? list.reloadError : null}
        onRetry={() => reload?.()}
      />
    </>
  );

  const caughtUp = showsWaiting ? (
    <EmptyState
      icon={<IconCircleCheck size={EMPTY_ICON_SIZE} />}
      title="All caught up"
      text="Nothing is waiting for your decision."
    />
  ) : (
    <EmptyState
      icon={<IconInbox size={EMPTY_ICON_SIZE} />}
      title="Nothing here"
      text="No proposals have this status."
    />
  );

  const view =
    id === null ? null : (
      <ProposalView
        key={id}
        id={id}
        chats={chats}
        setChats={setChats}
        model={model}
        onModelChange={setModel}
        onDecided={decided}
        onChanged={() => reload?.()}
      />
    );

  if (narrow && view !== null) {
    return (
      <Stack gap="sm" align="stretch">
        {guard}
        <Anchor href={hrefFor({ section: "inbox", id: null })} className={classes.back}>
          <IconArrowLeft size="1rem" aria-hidden /> Back to the list
        </Anchor>
        {view}
      </Stack>
    );
  }

  if (list.status === "loading") {
    return (
      <>
        {header}
        <Loading />
      </>
    );
  }

  if (list.status === "error" && view === null) {
    return (
      <>
        {header}
        <ErrorState message={list.message} onRetry={list.retry} />
      </>
    );
  }

  if (settled && proposals.length === 0 && view === null) {
    return (
      <>
        {header}
        {caughtUp}
      </>
    );
  }

  const items =
    list.status === "error" ? (
      <ErrorState message={list.message} onRetry={list.retry} />
    ) : proposals.length === 0 ? (
      caughtUp
    ) : (
      <ProposalList proposals={proposals} selectedId={id} onSelect={open} />
    );

  return (
    <div className={panes.screen}>
      {header}
      {narrow ? (
        items
      ) : (
        <div className={`${panes.panes ?? ""} ${classes.columns ?? ""}`} data-open>
          <div className={panes.pane}>{items}</div>
          <div key={id} className={panes.pane}>
            {view ?? (settled ? caughtUp : null)}
          </div>
        </div>
      )}
    </div>
  );
};
