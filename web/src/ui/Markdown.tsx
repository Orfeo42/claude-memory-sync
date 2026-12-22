import { Typography } from "@mantine/core";
import type { JSX } from "react";
import ReactMarkdown from "react-markdown";
import classes from "./Markdown.module.css";

type Props = {
  content: string;
};

export const Markdown = ({ content }: Props): JSX.Element => (
  <Typography className={classes.markdown}>
    <ReactMarkdown>{content}</ReactMarkdown>
  </Typography>
);
