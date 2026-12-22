import type { JSX } from "react";
import { formatBytes } from "../format";

type Props = {
  value: number;
};

export const Bytes = ({ value }: Props): JSX.Element => <>{formatBytes(value)}</>;
