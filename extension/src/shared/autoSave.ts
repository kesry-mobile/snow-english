import { isServerConfigured } from './constants';
import type {
  AutoSaveStatus,
  PagePassagePayload,
  PageTranslateState,
  SavePassageInput,
  SavePassageResult,
} from './types';

/**
 * 自动保存的纯逻辑（v0.3.0）：
 * - 划词翻译成功（单词/短语/句子）→ kind=sentence；
 * - 整页翻译完成或停止且有已翻译块 → kind=article；
 * - 未配置服务端（serverUrl 空或默认占位）或未登录时只入 passageQueue，不立即同步。
 */

/** 整页翻译结束（完成或停止）且有已翻译块时自动保存。 */
export function shouldAutoSavePage(state: PageTranslateState, translatedCount: number): boolean {
  return translatedCount > 0 && (state === 'translated' || state === 'stopped');
}

/** 划词翻译成功（单词/短语/句子）都自动保存为 kind=sentence 的 passage。 */
export function buildAutoSentencePassage(
  text: string,
  translation: string,
  sourceUrl: string,
): SavePassageInput {
  return {
    kind: 'sentence',
    title: '',
    sourceUrl,
    segments: [{ text, translation }],
    collectWords: true,
    auto: true,
  };
}

/** popup 快速翻译（无页面上下文，sourceUrl 为空）自动保存为 kind=sentence。 */
export function buildAutoQuickPassage(text: string, translation: string): SavePassageInput {
  return buildAutoSentencePassage(text, translation, '');
}

/** 整页翻译完成/停止后，把已翻译块自动保存为 kind=article 的 passage；无译文返回 null。 */
export function buildAutoArticlePassage(payload: PagePassagePayload): SavePassageInput | null {
  if (!payload.segments || payload.segments.length === 0) return null;
  return {
    kind: 'article',
    title: payload.title,
    sourceUrl: payload.sourceUrl,
    segments: payload.segments.map((segment) => ({ ...segment })),
    collectWords: true,
    auto: true,
  };
}

/** 是否应立即尝试同步自动保存内容：未配置服务端（空/默认占位）或未登录时只入本地队列。 */
export function shouldSyncAutoSave(serverUrl: string, hasToken: boolean): boolean {
  return isServerConfigured(serverUrl) && hasToken;
}

export function autoSaveStatusFromResult(result: Pick<SavePassageResult, 'synced'>): AutoSaveStatus {
  return result.synced ? 'saved' : 'queued';
}

export const AUTO_SAVE_STATUS_TEXT: Record<AutoSaveStatus, string> = {
  none: '未自动保存',
  saving: '正在自动保存…',
  saved: '已自动保存',
  queued: '已暂存，稍后同步',
  error: '自动保存失败',
};

export function autoSaveStatusText(status: AutoSaveStatus): string {
  return AUTO_SAVE_STATUS_TEXT[status] ?? AUTO_SAVE_STATUS_TEXT.none;
}
