import { parse } from "unbash";
import type {
  AndOr,
  Command,
  Node,
  Pipeline,
  Redirect,
  Script,
  Statement,
  Word,
  WordPart,
} from "unbash";

export type BashCommandOperator = "&&" | "||" | "|" | "|&" | "sequence";

export interface BashCommandEnvAssignment {
  readonly name: string | undefined;
  readonly value: string | undefined;
}

export interface BashCommandRedirect {
  readonly fileDescriptor: number | undefined;
  readonly operator: Redirect["operator"];
  readonly target: string;
}

export interface BashCommandInvocation {
  readonly argv: string[];
  /** 与 argv 对应的逐参数动态性标记（是否含变量/命令替换等），便于按参数精细校验。 */
  readonly argvDynamic?: readonly boolean[];
  readonly commandText: string;
  readonly envAssignments: BashCommandEnvAssignment[];
  readonly hasAssignmentPrefix: boolean;
  readonly hasDynamicWords: boolean;
  readonly hasRedirects: boolean;
  readonly name: string;
  readonly operatorBefore?: BashCommandOperator;
  readonly redirects: BashCommandRedirect[];
}

export interface BashCommandAnalysis {
  readonly commands: readonly BashCommandInvocation[];
  readonly hasDynamicWords: boolean;
  readonly hasParseErrors: boolean;
  readonly hasRedirects: boolean;
  readonly hasUnsupportedSyntax: boolean;
  readonly unsupportedNodeTypes: readonly string[];
}

const MAX_BASH_PARSE_LENGTH = 10_000;
const SUPPORTED_CONTAINER_NODES = new Set(["AndOr", "Pipeline", "Statement"]);
const NO_COMMANDS: readonly BashCommandInvocation[] = Object.freeze([]);
const NO_UNSUPPORTED_NODE_TYPES: readonly string[] = Object.freeze([]);

// 同一条命令在一次 Bash 工具调用里会被权限策略、read-file-sources、bash-semantics 的多个判定
// 与遥测各解析一遍（5~7 次），输入完全相同。解析是 command 的纯函数，因此缓存结果复用。
// 上限 256 条并在超出时整表清空：命令集合有界且只在本进程内使用，不需要淘汰精度。
const BASH_ANALYSIS_CACHE_MAX_ENTRIES = 256;
const bashAnalysisCache = new Map<string, BashCommandAnalysis>();

/**
 * unbash 4.0.1 的 readAnsiCQuoted 在 `$'...` 未闭合且最后一个字符是孤立反斜杠时
 * （例如 `$'\\`）内层扫描不前进，解析会永久卡死。这里在调用 parser 前按 shell 引号
 * 状态预检该形态，直接按语法错误返回，避免权限判定/工具调用线程被挂住。
 */
function hasUnterminatedAnsiCQuoteTrailingBackslash(command: string): boolean {
  if (!command.endsWith("\\")) return false;
  const len = command.length;
  const scanAnsiC = (
    start: number,
  ): { status: "closed"; nextIndex: number } | { status: "hang" | "unterminated" } => {
    let index = start;
    while (index < len) {
      const ch = command[index];
      if (ch === "\\") {
        if (index + 1 >= len) return { status: "hang" };
        index += 2;
        continue;
      }
      if (ch === "'") return { status: "closed", nextIndex: index + 1 };
      index += 1;
    }
    return { status: "unterminated" };
  };
  let index = 0;
  let mode: "normal" | "single" | "double" = "normal";
  while (index < len) {
    const ch = command[index];
    if (mode === "single") {
      if (ch === "'") mode = "normal";
      index += 1;
      continue;
    }
    if (ch === "\\") {
      index += 2;
      continue;
    }
    if (mode === "double") {
      if (ch === '"') {
        mode = "normal";
        index += 1;
        continue;
      }
      // unbash 4.0.1 在双引号内也会错误进入 readAnsiCQuoted，保留此预检并同步推进闭合游标。
      if (ch === "$" && command[index + 1] === "'") {
        const result = scanAnsiC(index + 2);
        if (result.status === "hang") return true;
        if (result.status !== "closed") return false;
        index = result.nextIndex;
        continue;
      }
      index += 1;
      continue;
    }
    if (ch === "'") {
      mode = "single";
      index += 1;
      continue;
    }
    if (ch === '"') {
      mode = "double";
      index += 1;
      continue;
    }
    if (ch === "$" && command[index + 1] === "'") {
      const result = scanAnsiC(index + 2);
      if (result.status === "hang") return true;
      if (result.status !== "closed") return false;
      // 推进到闭合单引号之后，避免外层把闭合引号误判为新单引号起点而漏检后续 $'\。
      index = result.nextIndex;
      continue;
    }
    index += 1;
  }
  return false;
}

export function analyzeBashCommand(command: string): BashCommandAnalysis {
  const cached = bashAnalysisCache.get(command);
  if (cached) {
    return cached;
  }

  const analysis = parseBashCommand(command);
  if (bashAnalysisCache.size >= BASH_ANALYSIS_CACHE_MAX_ENTRIES) {
    bashAnalysisCache.clear();
  }
  bashAnalysisCache.set(command, analysis);
  return analysis;
}

// 返回值会被缓存并在多个调用点之间共享，调用方只能读取；unsupportedNodeTypes 已冻结。
function parseBashCommand(command: string): BashCommandAnalysis {
  const trimmed = command.trim();
  if (trimmed.length === 0) {
    return emptyAnalysis();
  }
  if (command.length > MAX_BASH_PARSE_LENGTH) {
    return {
      ...emptyAnalysis(),
      hasParseErrors: true,
    };
  }
  if (hasUnterminatedAnsiCQuoteTrailingBackslash(command)) {
    return {
      ...emptyAnalysis(),
      hasParseErrors: true,
    };
  }

  let script: Script & { errors?: unknown[] };
  try {
    script = parse(command);
  } catch {
    return {
      ...emptyAnalysis(),
      hasParseErrors: true,
    };
  }

  const analysis: MutableBashCommandAnalysis = {
    commands: [],
    hasDynamicWords: false,
    hasParseErrors: Boolean(script.errors?.length),
    hasRedirects: false,
    unsupportedNodeTypes: new Set(),
  };

  for (let index = 0; index < script.commands.length; index += 1) {
    collectStatementCommands(command, script.commands[index]!, {
      analysis,
      operatorBefore: index === 0 ? undefined : "sequence",
      statementRedirects: [],
    });
  }

  return freezeAnalysis(analysis);
}

export function isBashCommandPermissionSafe(analysis: BashCommandAnalysis): boolean {
  return !analysis.hasParseErrors && !analysis.hasUnsupportedSyntax && !analysis.hasDynamicWords;
}

interface MutableBashCommandAnalysis {
  commands: BashCommandInvocation[];
  hasDynamicWords: boolean;
  hasParseErrors: boolean;
  hasRedirects: boolean;
  unsupportedNodeTypes: Set<string>;
}

interface CollectContext {
  analysis: MutableBashCommandAnalysis;
  operatorBefore?: BashCommandOperator;
  statementRedirects: Redirect[];
}

function collectStatementCommands(
  source: string,
  statement: Statement,
  context: CollectContext,
): void {
  if (statement.background) {
    context.analysis.unsupportedNodeTypes.add("background");
  }
  if (statement.redirects.length > 0) {
    context.analysis.hasRedirects = true;
    if (redirectsHaveDynamicWords(statement.redirects)) context.analysis.hasDynamicWords = true;
  }

  collectNodeCommands(source, statement.command, {
    ...context,
    statementRedirects: [...context.statementRedirects, ...statement.redirects],
  });
}

function collectNodeCommands(source: string, node: Node, context: CollectContext): void {
  switch (node.type) {
    case "Command":
      collectSimpleCommand(source, node, context);
      return;
    case "AndOr":
      collectAndOrCommands(source, node, context);
      return;
    case "Pipeline":
      collectPipelineCommands(source, node, context);
      return;
    case "Statement":
      collectStatementCommands(source, node, context);
      return;
    default:
      context.analysis.unsupportedNodeTypes.add(node.type);
  }
}

function collectAndOrCommands(source: string, node: AndOr, context: CollectContext): void {
  for (let index = 0; index < node.commands.length; index += 1) {
    collectNodeCommands(source, node.commands[index]!, {
      ...context,
      operatorBefore: index === 0 ? context.operatorBefore : node.operators[index - 1],
    });
  }
}

function collectPipelineCommands(source: string, node: Pipeline, context: CollectContext): void {
  for (let index = 0; index < node.commands.length; index += 1) {
    collectNodeCommands(source, node.commands[index]!, {
      ...context,
      operatorBefore: index === 0 ? context.operatorBefore : node.operators[index - 1],
    });
  }
}

function collectSimpleCommand(source: string, command: Command, context: CollectContext): void {
  const redirects = [...context.statementRedirects, ...command.redirects];
  const words = [command.name, ...command.suffix].filter(isWord);
  const argv = words.map(wordValue);
  const argvDynamic = words.map(wordHasDynamicParts);
  const envAssignments = command.prefix.map((assignment) => ({
    name: assignment.name,
    value: assignment.value ? wordValue(assignment.value) : undefined,
  }));
  const hasDynamicWords =
    argvDynamic.some(Boolean) ||
    command.prefix.some(
      (assignment) => assignment.value !== undefined && wordHasDynamicParts(assignment.value),
    ) ||
    redirectsHaveDynamicWords(redirects);

  if (hasDynamicWords) context.analysis.hasDynamicWords = true;
  if (redirects.length > 0) context.analysis.hasRedirects = true;

  const name = command.name ? wordValue(command.name) : "";
  context.analysis.commands.push({
    argv,
    argvDynamic,
    commandText: source.slice(command.pos, command.end),
    envAssignments,
    hasAssignmentPrefix: command.prefix.length > 0,
    hasDynamicWords,
    hasRedirects: redirects.length > 0,
    name,
    operatorBefore: context.operatorBefore,
    redirects: redirects.map((redirect) => ({
      fileDescriptor: redirect.fileDescriptor,
      operator: redirect.operator,
      target: redirectTargetValue(redirect),
    })),
  });
}

function redirectTargetValue(redirect: Redirect): string {
  if (redirect.target !== undefined) return wordValue(redirect.target);
  return redirect.content ?? "";
}

function redirectsHaveDynamicWords(redirects: Redirect[]): boolean {
  return redirects.some((redirect) => {
    return (
      (redirect.target !== undefined && wordHasDynamicParts(redirect.target)) ||
      (redirect.body !== undefined && wordHasDynamicParts(redirect.body))
    );
  });
}

function wordHasDynamicParts(word: Word): boolean {
  // 命令替换和进程替换会在主命令前执行，权限判断不能把它们当成普通 argv。
  return word.parts?.some(partHasDynamicExecution) ?? false;
}

function partHasDynamicExecution(part: WordPart): boolean {
  switch (part.type) {
    case "AnsiCQuoted":
    case "Literal":
    case "SingleQuoted":
      return false;
    case "DoubleQuoted":
    case "LocaleString":
      return part.parts.some(partHasDynamicExecution);
    case "CommandExpansion":
    case "ProcessSubstitution":
      return true;
    case "ArithmeticExpansion":
    case "BraceExpansion":
    case "ExtendedGlob":
    case "ParameterExpansion":
    case "SimpleExpansion":
      return true;
    default:
      return true;
  }
}

function wordValue(word: Word): string {
  return word.value ?? word.text;
}

function isWord(word: Word | undefined): word is Word {
  return word !== undefined;
}

function emptyAnalysis(): BashCommandAnalysis {
  return {
    commands: NO_COMMANDS,
    hasDynamicWords: false,
    hasParseErrors: false,
    hasRedirects: false,
    hasUnsupportedSyntax: false,
    unsupportedNodeTypes: NO_UNSUPPORTED_NODE_TYPES,
  };
}

function freezeAnalysis(analysis: MutableBashCommandAnalysis): BashCommandAnalysis {
  const unsupportedNodeTypes = [...analysis.unsupportedNodeTypes].filter(
    (type) => !SUPPORTED_CONTAINER_NODES.has(type),
  );

  return {
    commands: Object.freeze(analysis.commands),
    hasDynamicWords: analysis.hasDynamicWords,
    hasParseErrors: analysis.hasParseErrors,
    hasRedirects: analysis.hasRedirects,
    hasUnsupportedSyntax: unsupportedNodeTypes.length > 0,
    unsupportedNodeTypes: Object.freeze(unsupportedNodeTypes),
  };
}
