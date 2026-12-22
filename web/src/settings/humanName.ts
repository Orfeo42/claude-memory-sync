export const humanName = (name: string): string => {
  const words = name.replaceAll("-", " ").replaceAll("_", " ");
  return `${words.charAt(0).toUpperCase()}${words.slice(1)}`;
};
