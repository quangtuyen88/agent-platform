import {
  CancellationScope,
  defineSignal,
  isCancellation,
  proxyActivities,
  setHandler,
} from "@temporalio/workflow";
import type * as activities from "./activities";

const acts = proxyActivities<typeof activities>({
  startToCloseTimeout: "30 minutes",
  heartbeatTimeout: "30 seconds",
  retry: { maximumAttempts: 3 },
});

export const cancelSignal = defineSignal("cancel");
export const userMessageSignal = defineSignal<[string]>("user_message");
export const approvalSignal = defineSignal<[string]>("approval_decided");
export const takeoverSignal = defineSignal<[string]>("takeover");

export interface SessionInput {
  sessionId: string;
  repo: string;
  task: string;
  infoClass: string;
  trigger: string;
  slackThread?: string;
}

export interface SessionResult {
  status: "completed" | "failed" | "cancelled";
  prUrl?: string;
}

export async function SessionWorkflow(input: SessionInput): Promise<SessionResult> {
  let cancelled = false;
  const messages: string[] = [];
  setHandler(cancelSignal, () => {
    cancelled = true;
  });
  setHandler(userMessageSignal, (message: string) => {
    messages.push(message);
  });
  setHandler(approvalSignal, () => {
    messages.push("approval_decided:ignored_in_phase1");
  });
  setHandler(takeoverSignal, () => {
    messages.push("takeover:ignored_in_phase1");
  });

  let workspace: { name: string; namespace: string } | undefined;
  try {
    await acts.recordState(input.sessionId, "provisioning");
    await acts.audit(input.sessionId, "session.provisioning", "allow");
    workspace = await acts.createWorkspace(input);
    await acts.recordState(input.sessionId, "running");
    if (cancelled) {
      await acts.recordState(input.sessionId, "cancelled");
      return { status: "cancelled" };
    }
    const result = await acts.runAgent(workspace, input);
    if (messages.length > 0) {
      await acts.recordMessages(input.sessionId, messages);
    }
    await acts.mirror(input, result.prUrl);
    await acts.recordState(input.sessionId, "completed", result.prUrl);
    return { status: "completed", prUrl: result.prUrl };
  } catch (err) {
    const status = isCancellation(err) || cancelled ? "cancelled" : "failed";
    await CancellationScope.nonCancellable(async () => {
      await acts.recordState(input.sessionId, status);
      await acts.audit(input.sessionId, `session.${status}`, status);
    });
    if (status === "cancelled") return { status };
    throw err;
  } finally {
    if (workspace) {
      const current = workspace;
      await CancellationScope.nonCancellable(async () => {
        await acts.deleteWorkspace(current);
      });
    }
  }
}
