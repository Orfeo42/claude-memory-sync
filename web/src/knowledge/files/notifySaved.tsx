import { Anchor, Text } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { hrefFor } from "../../route";

export const notifySaved = (): void => {
  notifications.show({
    color: "green",
    title: "Saved",
    message: (
      <Text size="sm">
        The change is stored.{" "}
        <Anchor href={hrefFor({ section: "activity", view: "runs", id: null })} size="sm">
          See it in Activity
        </Anchor>
      </Text>
    ),
  });
};
