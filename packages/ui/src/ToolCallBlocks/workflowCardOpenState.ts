export const MAX_WORKFLOW_CARD_OPEN_STATES = 512;

export const workflowCardOpenState = new Map<string, boolean>();

export function rememberWorkflowCardOpenState(key: string, open: boolean): void {
  if (workflowCardOpenState.has(key)) workflowCardOpenState.delete(key);
  workflowCardOpenState.set(key, open);
  while (workflowCardOpenState.size > MAX_WORKFLOW_CARD_OPEN_STATES) {
    const oldest = workflowCardOpenState.keys().next().value;
    if (oldest === undefined) break;
    workflowCardOpenState.delete(oldest);
  }
}
