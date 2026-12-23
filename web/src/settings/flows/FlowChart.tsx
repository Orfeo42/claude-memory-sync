import { Badge, Group, Stack, Text, Title } from "@mantine/core";
import {
  IconArrowBackUp,
  IconArrowDown,
  IconArrowRight,
  IconMessage,
} from "@tabler/icons-react";
import { useId } from "react";
import type { JSX } from "react";
import { hrefFor } from "../../route";
import type { FlowChart as Chart, FlowChartStage, FlowChartStep } from "../../types";
import styles from "./FlowChart.module.css";

const ICON_SIZE = 20;

type StepBoxProps = {
  step: FlowChartStep;
  backTitle: string | null;
};

const StepBox = ({ step, backTitle }: StepBoxProps): JSX.Element => {
  const content = (
    <Stack gap="xs" align="flex-start">
      {step.when === "" ? null : <Text className={styles.when}>{step.when}</Text>}
      <Text fw={700}>{step.title}</Text>
      {step.description === "" ? null : <Text>{step.description}</Text>}
      {backTitle === null ? null : (
        <Group gap="xs" wrap="nowrap">
          <IconArrowBackUp size={ICON_SIZE} aria-hidden />
          <Text>{`back to ${backTitle}`}</Text>
        </Group>
      )}
      {step.prompt === null ? null : (
        <Group gap="xs">
          <IconMessage size={ICON_SIZE} aria-hidden />
          <Text fw={700} c="var(--mantine-color-anchor)">
            Open prompt
          </Text>
          {step.overridden ? <Badge variant="light">Changed</Badge> : null}
        </Group>
      )}
    </Stack>
  );

  return step.prompt === null ? (
    <div className={styles.box}>{content}</div>
  ) : (
    <a
      className={`${styles.box ?? ""} ${styles.prompt ?? ""}`}
      href={hrefFor({ section: "settings", page: "prompts", name: step.prompt })}
    >
      {content}
    </a>
  );
};

type LaneProps = {
  stage: FlowChartStage;
  titles: ReadonlyMap<string, string>;
};

const Lane = ({ stage, titles }: LaneProps): JSX.Element => {
  const headingId = useId();

  return (
    <section
      className={styles.lane}
      data-off={stage.off ? true : undefined}
      aria-labelledby={headingId}
    >
      <Stack gap="sm">
        <Stack gap={4}>
          <Group gap="sm">
            <Title order={4} id={headingId}>
              {stage.title}
            </Title>
            {stage.off ? (
              <Badge variant="outline" color="gray" c="var(--mantine-color-text)">
                Off
              </Badge>
            ) : null}
          </Group>
          {stage.note === "" ? null : <Text c="dimmed">{stage.note}</Text>}
        </Stack>
        <ol className={styles.steps}>
          {stage.steps.map((step, index) => (
            <li key={step.id} className={styles.step}>
              <span className={styles.connector} aria-hidden>
                {index === 0 ? null : (
                  <IconArrowRight className={styles.arrow} size={ICON_SIZE} />
                )}
              </span>
              <StepBox
                step={step}
                backTitle={
                  step.back_to === null ? null : (titles.get(step.back_to) ?? step.back_to)
                }
              />
            </li>
          ))}
        </ol>
      </Stack>
    </section>
  );
};

type Props = {
  chart: Chart;
};

export const FlowChart = ({ chart }: Props): JSX.Element => {
  const titles = new Map(
    chart.stages.flatMap((stage) => stage.steps.map((step) => [step.id, step.title])),
  );

  return (
    <Stack gap="md">
      <Group gap="lg">
        <Group gap="xs" wrap="nowrap">
          <span className={`${styles.swatch ?? ""} ${styles.prompt ?? ""}`} aria-hidden>
            <IconMessage size={ICON_SIZE} />
          </span>
          <Text>Step with a prompt: opens the prompt</Text>
        </Group>
        <Group gap="xs" wrap="nowrap">
          <span className={styles.swatch} aria-hidden />
          <Text>Step without a prompt</Text>
        </Group>
      </Group>
      <ol className={styles.stages} aria-label="Stages">
        {chart.stages.map((stage, index) => (
          <li key={stage.id}>
            {index === 0 ? null : (
              <div className={styles.between} aria-hidden>
                <IconArrowDown size={ICON_SIZE} />
              </div>
            )}
            <Lane stage={stage} titles={titles} />
          </li>
        ))}
      </ol>
    </Stack>
  );
};
