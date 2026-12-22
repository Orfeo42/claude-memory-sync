import type { JSX } from "react";
import { LibraryPage } from "../../LibraryPage";

type Props = {
  path: string | null;
};

export const FilesPage = ({ path }: Props): JSX.Element => (
  <div className="legacy">
    <LibraryPage path={path} />
  </div>
);
