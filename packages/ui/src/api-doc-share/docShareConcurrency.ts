/**
 * 防止异步读覆盖更新的写结果：
 * - 读开始后、完成前发生过新的 mutation，则丢弃该旧读结果；
 * - 并发多个读仅应用最后一个发起的读结果；
 * - 并发 mutation 仅应用不早于已应用版本的快照。
 */
export class ProjectionFreshnessGuard {
  private mutationVersion = 0;
  private appliedMutationVersion = 0;
  private latestReadId = 0;

  beginMutation(): number {
    this.mutationVersion += 1;
    return this.mutationVersion;
  }

  shouldApplyMutation(version: number): boolean {
    if (version < this.appliedMutationVersion) return false;
    this.appliedMutationVersion = version;
    return true;
  }

  beginRead(): { shouldApply: () => boolean } {
    const readId = ++this.latestReadId;
    const versionAtStart = this.mutationVersion;
    return {
      shouldApply: () => this.latestReadId === readId && this.mutationVersion === versionAtStart,
    };
  }
}

export interface SelectionUpdateQueue {
  enqueue: (
    projectKey: string,
    fallbackPrev: readonly string[],
    update: (prev: string[]) => string[],
  ) => Promise<boolean>;
  /** 服务端会原子改写勾选集合的操作（如忽略目录联动取消勾选），进同一队列并用服务端返回的最新值刷新缓存。 */
  enqueueAuthoritative: (
    projectKey: string,
    fallbackPrev: readonly string[],
    runAuthoritative: () => Promise<string[] | null>,
  ) => Promise<boolean>;
}

/**
 * 勾选集合的串行 read-modify-write 队列。
 * 每次传入的是「基于最新已提交值计算增量」的 updater（prev => next），而不是预先算好的数组：
 * 即使连续快速点击多项，后一次也在前一次落盘返回的真实结果上计算，绝不丢失前一次勾选；
 * 单次失败回退到本次执行前的已提交值，后续任务不受失败增量污染。
 */
export function createSelectionUpdateQueue(
  commit: (projectKey: string, nextPaths: string[]) => Promise<string[] | null>,
): SelectionUpdateQueue {
  let chain: Promise<unknown> = Promise.resolve();
  const committedByProject = new Map<string, string[]>();

  return {
    enqueue(projectKey, fallbackPrev, update) {
      const run = async (): Promise<boolean> => {
        const prev = committedByProject.get(projectKey) ?? [...fallbackPrev];
        const next = update([...prev]);
        try {
          const committed = await commit(projectKey, next);
          if (committed !== null) {
            committedByProject.set(projectKey, [...committed]);
            return true;
          }
        } catch {
          // 网络/Host 异常按失败处理，队列继续执行后续任务。
        }
        committedByProject.set(projectKey, [...prev]);
        return false;
      };
      const nextTask = chain.then(run, run);
      chain = nextTask.then(
        () => undefined,
        () => undefined,
      );
      return nextTask;
    },
    enqueueAuthoritative(projectKey, fallbackPrev, runAuthoritative) {
      const run = async (): Promise<boolean> => {
        const prev = committedByProject.get(projectKey) ?? [...fallbackPrev];
        try {
          const committed = await runAuthoritative();
          if (committed !== null) {
            committedByProject.set(projectKey, [...committed]);
            return true;
          }
        } catch {
          // 异常按失败处理。
        }
        committedByProject.set(projectKey, [...prev]);
        return false;
      };
      const nextTask = chain.then(run, run);
      chain = nextTask.then(
        () => undefined,
        () => undefined,
      );
      return nextTask;
    },
  };
}
