import type { ReactNode } from "react";

interface ConversationBottomDockStackProps {
  /** 编排活动状态条：始终位于队列面板之上。 */
  orchestrationStrip?: ReactNode;
  /** 队列面板：紧邻 composer，本身带贴合 composer 的负下边距。 */
  queuePanel?: ReactNode;
  /** 权限/问答等待态。 */
  interactionDialogs?: ReactNode;
}

/**
 * bottom dock 上方的纵向堆叠顺序。
 *
 * 编排状态条必须排在队列面板前面：队列面板用负下边距把下沿垫到 composer
 * 底下形成贴合，若状态条排在它后面，负边距会把状态条向上拽进面板底部，
 * 两者互相覆盖。把顺序收敛到这里，避免两个入口各自插入时再次错位。
 */
export function ConversationBottomDockStack({
  orchestrationStrip,
  queuePanel,
  interactionDialogs,
}: ConversationBottomDockStackProps) {
  return (
    <>
      {orchestrationStrip}
      {queuePanel}
      {interactionDialogs}
    </>
  );
}
