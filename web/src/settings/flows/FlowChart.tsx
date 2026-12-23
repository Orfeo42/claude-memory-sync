import { Badge, Group, Stack, Text, Title, VisuallyHidden } from "@mantine/core";
import {
  IconArrowDown,
  IconArrowRight,
  IconArrowUp,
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
  when: string;
};

const StepBox = ({ step, when }: StepBoxProps): JSX.Element => {
  const content = (
    <Stack gap="xs" align="flex-start">
      {when === "" ? null : <Text className={styles.when}>{when}</Text>}
      <Text fw={700}>{step.title}</Text>
      {step.description === "" ? null : <Text>{step.description}</Text>}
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

type Node = {
  step: FlowChartStep;
  branches: FlowChartStep[];
};

const Lane = ({ stage }: { stage: FlowChartStage }): JSX.Element => {
  const headingId = useId();
  const nodes: Node[] = [];
  for (const step of stage.steps) {
    const previous = nodes.at(-1);
    if (previous !== undefined && previous.step.id === step.back_to) {
      previous.branches.push(step);
    } else {
      nodes.push({ step, branches: [] });
    }
  }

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
          {nodes.map(({ step, branches }, index) => (
            <li key={step.id} className={styles.step}>
              <div className={styles.main}>
                {index === 0 ? null : (
                  <span className={styles.connector} aria-hidden>
                    <IconArrowRight className={styles.arrow} size={ICON_SIZE} />
                  </span>
                )}
                <StepBox step={step} when={step.when} />
              </div>
              {branches.length === 0 ? null : (
                <ol className={styles.branches}>
                  {branches.map((branch) => (
                    <li key={branch.id}>
                      <div className={styles.loop}>
                        <span className={styles.way}>
                          <IconArrowDown size={ICON_SIZE} aria-hidden />
                          {branch.when === "" ? null : (
                            <Text component="span">{branch.when}</Text>
                          )}
                        </span>
                        <span className={styles.way} aria-hidden>
                          <IconArrowUp size={ICON_SIZE} />
                          <Text component="span">back</Text>
                        </span>
                      </div>
                      <StepBox step={branch} when="" />
                      <VisuallyHidden>{`Goes back to ${step.title}`}</VisuallyHidden>
                    </li>
                  ))}
                </ol>
              )}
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
            <Lane stage={stage} />
          </li>
        ))}
      </ol>
    </Stack>
  );
};
