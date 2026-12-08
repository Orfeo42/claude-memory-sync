import type { JSX } from "react";
import { formatBytes } from "./format";
import type { LibraryFile } from "./types";

type LibraryTableProps = {
  title: string;
  files: readonly LibraryFile[];
  column: "none" | "paths" | "uses";
};

const USAGE_WINDOW_DAYS = 30;

const COLUMN_HEADER = {
  none: null,
  paths: "Paths",
  uses: "Used",
} as const;

const libraryHref = (path: string): string =>
  `#/library/${encodeURIComponent(path)}`;

export const LibraryTable = ({
  title,
  files,
  column,
}: LibraryTableProps): JSX.Element => {
  const header = COLUMN_HEADER[column];

  return (
    <section className="stack" aria-label={title}>
      <h3>{title}</h3>
      {files.length === 0 ? (
        <p className="hint">No files.</p>
      ) : (
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>Name</th>
                <th>Kind</th>
                {header !== null && <th>{header}</th>}
                <th>Description</th>
                <th>Size</th>
              </tr>
            </thead>
            <tbody>
              {files.map((file) => (
                <tr key={file.path}>
                  <td>
                    <a href={libraryHref(file.path)}>{file.name}</a>
                    {file.pending_proposal && (
                      <>
                        {" "}
                        <span className="badge">review pending</span>
                      </>
                    )}
                  </td>
                  <td>{file.kind}</td>
                  {column === "paths" && (
                    <td>
                      {file.paths.map((glob) => (
                        <div key={glob}>
                          <code>{glob}</code>
                        </div>
                      ))}
                    </td>
                  )}
                  {column === "uses" && (
                    <td>
                      {file.kind === "skill"
                        ? `${String(file.uses)} uses, ${String(USAGE_WINDOW_DAYS)} days`
                        : ""}
                    </td>
                  )}
                  <td>{file.description}</td>
                  <td>{formatBytes(file.bytes)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
};
