import { ApiError, getGraphNode, getLibraryFile } from "../../api";
import type { LibraryContent, NodeDetail } from "../../types";

const NOT_FOUND = 404;
const NOT_EDITABLE = 422;

export type LoadedFile = {
  content: string;
  file: LibraryContent | null;
  detail: NodeDetail | null;
};

export const loadFile = async (path: string, signal: AbortSignal): Promise<LoadedFile> => {
  const [file, detail] = await Promise.all([
    getLibraryFile(path, signal).catch((error: unknown) => {
      if (error instanceof ApiError && (error.status === NOT_FOUND || error.status === NOT_EDITABLE)) {
        return null;
      }
      throw error;
    }),
    getGraphNode(path, signal).catch((error: unknown) => {
      if (error instanceof ApiError && error.status === NOT_FOUND) {
        return null;
      }
      throw error;
    }),
  ]);
  const content = file?.content ?? detail?.content;
  if (content === undefined) {
    throw new ApiError("This file was not found.", NOT_FOUND);
  }
  return { content, file, detail };
};
