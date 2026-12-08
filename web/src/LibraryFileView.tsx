import { useEffect, useState } from "react";
import type { JSX } from "react";
import { errorMessage, getLibraryFile } from "./api";
import { ImprovePanel } from "./ImprovePanel";
import { NoteBody } from "./NoteView";
import type { LibraryContent } from "./types";

type LibraryFileViewProps = {
  path: string;
};

export const LibraryFileView = ({
  path,
}: LibraryFileViewProps): JSX.Element => {
  const [file, setFile] = useState<LibraryContent | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reloads, setReloads] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    const load = async (): Promise<void> => {
      try {
        setFile(await getLibraryFile(path, controller.signal));
        setError(null);
      } catch (loadError: unknown) {
        if (!controller.signal.aborted) {
          setError(errorMessage(loadError));
        }
      }
    };
    void load();
    return () => {
      controller.abort();
    };
  }, [path, reloads]);

  return (
    <article className="stack knowledge-text">
      <p>
        <a href="#/library">Back to Library</a>
      </p>
      <h2>{path}</h2>
      {error !== null && (
        <p className="error-text" role="alert">
          {error}
        </p>
      )}
      {file === null && error === null && <p className="hint">Loading…</p>}
      {file !== null && file.path === path && <NoteBody content={file.content} />}
      <ImprovePanel
        key={path}
        path={path}
        onReload={() => {
          setReloads((count) => count + 1);
        }}
      />
    </article>
  );
};
