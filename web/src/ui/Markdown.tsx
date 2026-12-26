import { Typography } from "@mantine/core";
import type { JSX } from "react";
import ReactMarkdown from "react-markdown";
import type { Components } from "react-markdown";
import remarkBreaks from "remark-breaks";
import classes from "./Markdown.module.css";

const IMAGES_AS_TEXT: Components = {
  img: ({ alt }) => <span>[image: {alt}]</span>,
};

type Props = {
  content: string;
  keepLineBreaks?: boolean;
  imagesAsText?: boolean;
};

export const Markdown = ({
  content,
  keepLineBreaks = false,
  imagesAsText = false,
}: Props): JSX.Element => (
  <Typography className={classes.markdown}>
    <ReactMarkdown
      remarkPlugins={keepLineBreaks ? [remarkBreaks] : []}
      components={imagesAsText ? IMAGES_AS_TEXT : {}}
    >
      {content}
    </ReactMarkdown>
  </Typography>
);
