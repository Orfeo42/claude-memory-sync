export const formatTime = (iso: string | null | undefined): string =>
  iso === null || iso === undefined || iso === ""
    ? "—"
    : new Date(iso).toLocaleString();

export const formatBytes = (bytes: number): string =>
  bytes < 1024 ? `${String(bytes)} B` : `${(bytes / 1024).toFixed(1)} KiB`;

export const formatUnixTime = (seconds: number): string =>
  seconds <= 0 ? "—" : new Date(seconds * 1000).toLocaleString();

const FRONTMATTER = /^---\r?\n[\s\S]*?\r?\n---\r?\n?/;

export const stripFrontmatter = (content: string): string =>
  content.replace(FRONTMATTER, "");
