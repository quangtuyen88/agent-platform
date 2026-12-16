export interface WorkflowStep {
  kind: "agent" | "code";
  name: string;
}

export async function runAIWorkflow(steps: WorkflowStep[], run: (step: WorkflowStep) => Promise<string>): Promise<string[]> {
  const results: string[] = [];
  for (const step of steps) {
    if (step.kind !== "agent" && step.kind !== "code") {
      throw new Error(`unknown step ${step.kind}`);
    }
    results.push(await run(step));
  }
  return results;
}
