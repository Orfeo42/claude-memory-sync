import type { JSX } from "react";
import classes from "./Diff.module.css";

type Kind = "meta" | "added" | "removed" | "context";

type Line = {
  number: number;
  kind: Kind;
  text: string;
};

const FILE_HEADER = /^(---|\+\+\+|index |new file|deleted file)/;

const classify = (diff: string): Line[] => {
  let inHunk = false;
  return diff
    .replace(/\n$/, "")
    .split("\n")
    .map((text, number) => {
      if (text.startsWith("@@") || text.startsWith("diff ")) {
        inHunk = text.startsWith("@@");
        return { number, text, kind: "meta" };
      }
      if (!inHunk && FILE_HEADER.test(text)) {
        return { number, text, kind: "meta" };
      }
      if (text.startsWith("+")) {
        return { number, text, kind: "added" };
      }
      if (text.startsWith("-")) {
        return { number, text, kind: "removed" };
      }
      return { number, text, kind: "context" };
    });
};

type Props = {
  text: string;
  label?: string;
};

export const Diff = ({ text, label = "Diff" }: Props): JSX.Element => (
  <pre className={classes.block} role="region" aria-label={label} tabIndex={0}>
    <code className={classes.lines}>
      {classify(text).map((line) => (
        <span key={line.number} className={classes[line.kind]} data-kind={line.kind}>
          {`${line.text}\n`}
        </span>
      ))}
    </code>
  </pre>
);
