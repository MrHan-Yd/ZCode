import type {
  GitRepositoryRequest,
  GitWorktreeCreateRequest,
  GitWorktreeCreateResult,
  GitWorktreeFailureCode,
  GitWorktreeInfo,
  GitWorktreeMutationResult,
  GitWorktreeRemoveRequest,
  GitWorktreeSuggestion,
} from "@zcode/shared";
import { ServiceChannels } from "@zcode/shared";
import { createServiceDescriptor } from "../descriptors.js";

export interface IGitWorktreeService {
  /** 生成默认目录与分支名；不创建任何东西。 */
  suggest(params: GitRepositoryRequest): Promise<GitWorktreeSuggestion>;
  list(params: GitRepositoryRequest): Promise<GitWorktreeInfo[]>;
  create(params: GitWorktreeCreateRequest): Promise<GitWorktreeCreateResult>;
  remove(params: GitWorktreeRemoveRequest): Promise<GitWorktreeMutationResult>;
  prune(params: GitRepositoryRequest): Promise<GitWorktreeMutationResult>;
}

export const IGitWorktreeService = createServiceDescriptor<IGitWorktreeService>(
  ServiceChannels.GitWorktree,
);

export type { GitWorktreeFailureCode };
