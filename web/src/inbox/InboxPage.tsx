import { Anchor, Button, Group, NativeSelect, Stack, Title } from "@mantine/core";
import { useMediaQuery } from "@mantine/hooks";
import { IconArrowLeft, IconCircleCheck, IconInbox } from "@tabler/icons-react";
import { useEffect, useState } from "react";
import type { JSX } from "react";
import { listHabitSuggestions, listProposals } from "../api";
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
import { FILTERS, SUGGESTION_STATUSES } from "./filters";
import type { Filter } from "./filters";
import classes from "./Inbox.module.css";
import { InboxList } from "./InboxList";
import { displayName, isRunning, POLL_MS } from "./proposal";
import { ProposalView } from "./ProposalView";
import { SUGGESTION_KINDS } from "./suggestion";
import { SuggestionView } from "./SuggestionView";
import { isChatMessage, MODELS } from "../types";
import type { Model } from "../types";

const NARROW_QUERY = "(max-width: 61.99em)";
const EMPTY_ICON_SIZE = 32;

type Props = {
  id: string | null;
  habit?: boolean;
};

const open = (id: string | null): void => {
  window.location.hash = hrefFor({ section: "inbox", id });
};

const openSuggestion = (id: string): void => {
  window.location.hash = hrefFor({ section: "inbox", id, habit: true });
};

export const InboxPage = ({ id, habit = false }: Props): JSX.Element => {
  const [filter, setFilter] = useState<Filter>("open");
  const [chats, setChats] = useState<Chats>({});
  const [model, setModel] = useState<Model>("sonnet");
  const narrow = useMediaQuery(NARROW_QUERY, false, { getInitialValueInEffect: false });
  const list = useLoad(
    (signal) => listProposals(filter === "open" ? undefined : filter, signal),
    [filter],
  );
  const suggested = useLoad(
    (signal) => {
      const status = SUGGESTION_STATUSES[filter];
      return status === undefined ? Promise.resolve([]) : listHabitSuggestions(status, signal);
    },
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
  const suggestions = suggested.status === "ready" ? suggested.data : [];
  const suggestionsSettled =
    suggested.status === "error" || (suggested.status === "ready" && !suggested.reloading);
  const listSettled = settled || list.status === "error";
  const firstSuggestion = showsWaiting
    ? suggestions.find((suggestion) => suggestion.status === "pending")
    : undefined;
  const fallback = first === undefined ? null : hrefFor({ section: "inbox", id: first.id });
  const preselected =
    !narrow && id === null && listSettled && suggestionsSettled
      ? firstSuggestion === undefined
        ? fallback
        : hrefFor({ section: "inbox", id: firstSuggestion.id, habit: true })
      : null;

  useEffect(() => {
    if (preselected !== null) {
      window.location.replace(preselected);
    }
  }, [preselected]);

  const running = proposals.some(isRunning);
  const reload = list.status === "ready" ? list.reload : null;
  const reloading = list.status === "ready" && list.reloading;

  useAutoReload(running && !reloading ? reload : null, POLL_MS);

  const reloadSuggestions = suggested.status === "ready" ? suggested.reload : null;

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

  const suggestionDecided = (decidedId: string): void => {
    reloadSuggestions?.();
    const here = [
      hrefFor({ section: "inbox", id: null }),
      hrefFor({ section: "inbox", id: decidedId, habit: true }),
    ];
    if (!here.includes(window.location.hash)) {
      return;
    }
    const position = suggestions.findIndex((suggestion) => suggestion.id === decidedId);
    const others = [...suggestions.slice(position + 1), ...suggestions.slice(0, position + 1)];
    const next = others.find(
      (suggestion) => suggestion.status === "pending" && suggestion.id !== decidedId,
    );
    if (next !== undefined) {
      openSuggestion(next.id);
      return;
    }
    open(proposals.find((proposal) => proposal.status === "pending")?.id ?? null);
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
        description="Changes to your knowledge and habits that need your decision."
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
            <Button
              variant="default"
              size="md"
              loading={reloading || (suggested.status === "ready" && suggested.reloading)}
              onClick={() => {
                reload?.();
                reloadSuggestions?.();
              }}
            >
              Refresh
            </Button>
          </Group>
        }
      />
      <ReloadAlert
        error={list.status === "ready" ? list.reloadError : null}
        onRetry={() => reload?.()}
      />
      <ReloadAlert
        error={suggested.status === "ready" ? suggested.reloadError : null}
        onRetry={() => reloadSuggestions?.()}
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
    id === null ? null : habit ? (
      <SuggestionView
        key={id}
        id={id}
        onDecided={suggestionDecided}
        onChanged={() => reloadSuggestions?.()}
      />
    ) : (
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

  if (list.status === "loading" || suggested.status === "loading") {
    return (
      <>
        {header}
        <Loading />
      </>
    );
  }

  const noSuggestions = suggested.status === "ready" && suggestions.length === 0;

  if (list.status === "error" && noSuggestions && view === null) {
    return (
      <>
        {header}
        <ErrorState message={list.message} onRetry={list.retry} />
      </>
    );
  }

  if (settled && proposals.length === 0 && noSuggestions && view === null) {
    return (
      <>
        {header}
        {caughtUp}
      </>
    );
  }

  const changes =
    list.status === "error" ? (
      <ErrorState message={list.message} onRetry={list.retry} />
    ) : proposals.length === 0 ? (
      noSuggestions ? caughtUp : null
    ) : (
      <InboxList
        label="Proposals"
        items={proposals.map((proposal) => ({
          id: proposal.id,
          href: hrefFor({ section: "inbox", id: proposal.id }),
          name: displayName(proposal.name),
          status: proposal.status,
          kind: proposal.kind,
          createdAt: proposal.created_at,
          counts: `${String(proposal.file_count)} ${proposal.file_count === 1 ? "file" : "files"}${
            proposal.deleted_count > 0 ? `, ${String(proposal.deleted_count)} deleted` : ""
          }`,
          reason: proposal.reason ?? "",
          error: proposal.error ?? null,
        }))}
        selectedId={habit ? null : id}
        onSelect={open}
      />
    );

  const items = noSuggestions ? (
    changes
  ) : (
    <Stack gap="md">
      <Stack gap="xs" component="section">
        <Title order={3} size="h4">
          Habits
        </Title>
        {suggested.status === "error" ? (
          <ErrorState message={suggested.message} onRetry={suggested.retry} />
        ) : (
          <InboxList
            label="Habits"
            items={suggestions.map((suggestion) => ({
              id: suggestion.id,
              href: hrefFor({ section: "inbox", id: suggestion.id, habit: true }),
              name: suggestion.name,
              status: suggestion.status,
              kind: SUGGESTION_KINDS[suggestion.kind],
              createdAt: suggestion.created_at,
              counts: `${String(suggestion.case_ids.length)} ${
                suggestion.case_ids.length === 1 ? "case" : "cases"
              }`,
              reason: suggestion.reason,
              error: null,
            }))}
            selectedId={habit ? id : null}
            onSelect={openSuggestion}
          />
        )}
      </Stack>
      {(list.status === "error" || proposals.length > 0) && (
        <Stack gap="xs" component="section">
          <Title order={3} size="h4">
            Changes
          </Title>
          {changes}
        </Stack>
      )}
    </Stack>
  );

  return (
    <div className={panes.screen}>
      {header}
      {narrow ? (
        items
      ) : (
        <div className={`${panes.panes ?? ""} ${classes.columns ?? ""}`} data-open>
          <div className={panes.pane}>{items}</div>
          <div key={`${String(habit)}:${String(id)}`} className={panes.pane}>
            {view ?? (settled && noSuggestions ? caughtUp : null)}
          </div>
        </div>
      )}
    </div>
  );
};
