import type { TopicSummary } from "./types";

export type Toggled = Record<string, boolean>;

export const topicChain = (
  topics: readonly TopicSummary[],
  slug: string,
): TopicSummary[] => {
  const bySlug = new Map(topics.map((topic) => [topic.slug, topic]));
  const chain: TopicSummary[] = [];
  let current = bySlug.get(slug);
  while (current !== undefined && !chain.includes(current)) {
    chain.unshift(current);
    current = bySlug.get(current.parent);
  }
  return chain;
};

const matches = (topic: TopicSummary, needle: string): boolean =>
  topic.slug.toLowerCase().includes(needle) ||
  topic.description.toLowerCase().includes(needle);

export const isTopicOpen = (
  topics: readonly TopicSummary[],
  topic: TopicSummary,
  toggled: Toggled,
  selectedSlug: string | null,
): boolean => {
  const onPath =
    selectedSlug !== null &&
    topicChain(topics, selectedSlug).some((member) => member.slug === topic.slug);
  return toggled[topic.slug] ?? (topic.depth === 0 || onPath);
};

export const visibleTopics = (
  topics: readonly TopicSummary[],
  filter: string,
  toggled: Toggled,
  selectedSlug: string | null,
): TopicSummary[] => {
  const needle = filter.trim().toLowerCase();
  if (needle === "") {
    return topics.filter((topic) =>
      topicChain(topics, topic.slug)
        .slice(0, -1)
        .every((ancestor) => isTopicOpen(topics, ancestor, toggled, selectedSlug)),
    );
  }
  const keep = new Set<string>();
  for (const topic of topics) {
    if (matches(topic, needle)) {
      topicChain(topics, topic.slug).forEach((member) => keep.add(member.slug));
    }
  }
  return topics.filter((topic) => keep.has(topic.slug));
};
