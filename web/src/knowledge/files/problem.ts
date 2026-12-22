import { ApiError, errorMessage } from "../../api";

const CONFLICT = 409;
const INVALID = 422;

export type Problem = {
  title: string;
  message: string;
  conflict: boolean;
};

export const toProblem = (error: unknown): Problem => {
  const status = error instanceof ApiError ? error.status : null;
  if (status === CONFLICT) {
    return { title: "The file changed since you opened it", message: errorMessage(error), conflict: true };
  }
  if (status === INVALID) {
    return { title: "The change is not valid", message: errorMessage(error), conflict: false };
  }
  return { title: "Something went wrong", message: errorMessage(error), conflict: false };
};
