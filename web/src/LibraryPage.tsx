import { useEffect, useState } from "react";
import type { JSX } from "react";
import { errorMessage, getLibrary } from "./api";
import { LibraryFileView } from "./LibraryFileView";
import { LibraryTable } from "./LibraryTable";
import { formatBytes } from "./format";
import type { Library, LibraryFile } from "./types";

type LibraryPageProps = {
  path: string | null;
};

const inScope = (
  files: readonly LibraryFile[],
  scope: LibraryFile["scope"],
): LibraryFile[] => files.filter((file) => file.scope === scope);

export const LibraryPage = ({ path }: LibraryPageProps): JSX.Element => {
  const [library, setLibrary] = useState<Library | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (path !== null) {
      return;
    }
    const controller = new AbortController();
    const load = async (): Promise<void> => {
      try {
        setLibrary(await getLibrary(controller.signal));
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
  }, [path]);

  if (path !== null) {
    return <LibraryFileView path={path} />;
  }
  if (error !== null) {
    return (
      <p className="error-text" role="alert">
        {error}
      </p>
    );
  }
  if (library === null) {
    return <p className="hint">Loading…</p>;
  }

  return (
    <div className="stack">
      <h2>Library</h2>
      <p>
        Always loaded: {formatBytes(library.always_loaded_bytes)} in{" "}
        {inScope(library.files, "always").length} files
      </p>
      <LibraryTable
        title="Always loaded"
        files={inScope(library.files, "always")}
        column="none"
      />
      <LibraryTable
        title="Loaded by file type"
        files={inScope(library.files, "paths")}
        column="paths"
      />
      <LibraryTable
        title="On demand"
        files={inScope(library.files, "on-demand")}
        column="uses"
      />
    </div>
  );
};
