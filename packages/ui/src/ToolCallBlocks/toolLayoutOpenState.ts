export const MAX_TOOL_LAYOUT_OPEN_STATES = 512;

export const toolLayoutOpenState = new Map<string, boolean>();

export function rememberToolLayoutOpenState(key: string, open: boolean): void {
  if (toolLayoutOpenState.has(key)) toolLayoutOpenState.delete(key);
  toolLayoutOpenState.set(key, open);
  while (toolLayoutOpenState.size > MAX_TOOL_LAYOUT_OPEN_STATES) {
    const oldest = toolLayoutOpenState.keys().next().value;
    if (oldest === undefined) break;
    toolLayoutOpenState.delete(oldest);
  }
}
