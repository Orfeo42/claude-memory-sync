type FlowText = {
  title: string;
  description: string;
};

const FLOW_TEXTS: Readonly<Record<string, FlowText>> = {
  intake: { title: "Intake", description: "Takes in what the machines send." },
  dream: { title: "Dream", description: "Nightly clean-up and reorganisation." },
  "proposal-apply": { title: "Proposal apply", description: "Writes approved proposals into the store." },
};

export const flowText = (name: string): FlowText => FLOW_TEXTS[name] ?? { title: name, description: "" };
