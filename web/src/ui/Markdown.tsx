import { Typography } from "@mantine/core";
import type { JSX } from "react";
import ReactMarkdown from "react-markdown";
import remarkBreaks from "remark-breaks";
import classes from "./Markdown.module.css";

type Props = {
  content: string;
  keepLineBreaks?: boolean;
};

export const Markdown = ({ content, keepLineBreaks = false }: Props): JSX.Element => (
  <Typography className={classes.markdown}>
    <ReactMarkdown remarkPlugins={keepLineBreaks ? [remarkBreaks] : []}>{content}</ReactMarkdown>
  </Typography>
);
