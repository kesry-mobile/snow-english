import { ProviderError } from '../types';
import type { ProviderFn, ProviderRequest } from '../translate';

/**
 * Chrome 内置翻译 API（Chrome 138+ 的 Translator API）。
 *
 * 仅在网页上下文（content script）中可用：
 *   const translator = await Translator.create({ sourceLanguage, targetLanguage });
 *   await translator.translate(text);
 *
 * background 收到 chrome 源请求时，会转发给当前 tab 的内容脚本执行；
 * 内容脚本检测不到 globalThis.Translator 时返回 PROVIDER_UNAVAILABLE。
 */

interface ChromeTranslatorInstance {
  translate(text: string): Promise<string>;
  destroy?(): void;
}

interface ChromeTranslatorFactory {
  availability?(options: { sourceLanguage: string; targetLanguage: string }): Promise<string>;
  create(options: { sourceLanguage: string; targetLanguage: string }): Promise<ChromeTranslatorInstance>;
}

function getTranslatorFactory(): ChromeTranslatorFactory | null {
  const candidate = (globalThis as unknown as { Translator?: unknown }).Translator;
  if (!candidate || (typeof candidate !== 'object' && typeof candidate !== 'function')) return null;
  const factory = candidate as Partial<ChromeTranslatorFactory>;
  if (typeof factory.create !== 'function') return null;
  return factory as ChromeTranslatorFactory;
}

/** 当前环境是否提供 Translator API。 */
export function isChromeTranslatorAvailable(): boolean {
  return getTranslatorFactory() !== null;
}

/** 把扩展语言代码映射为 Chrome 内置翻译使用的 BCP 47 代码。 */
export function toChromeLanguage(lang: string, fallback: string): string {
  if (!lang || lang === 'auto') return fallback;
  const map: Record<string, string> = {
    'zh-Hans': 'zh',
    'zh-CN': 'zh',
    'zh-Hant': 'zh-Hant',
    'zh-TW': 'zh-Hant',
  };
  return map[lang] ?? lang;
}

export async function translateChromeBuiltin(req: ProviderRequest): Promise<string> {
  const factory = getTranslatorFactory();
  if (!factory) {
    throw new ProviderError('PROVIDER_UNAVAILABLE', '当前浏览器不支持 Chrome 内置翻译（需要 Chrome 138+）', {
      provider: 'chrome',
    });
  }

  // Translator API 不支持源语言自动检测；auto 时按本扩展的使用场景默认 en。
  const sourceLanguage = toChromeLanguage(req.from, 'en');
  const targetLanguage = toChromeLanguage(req.to, 'zh');
  if (sourceLanguage === targetLanguage) {
    throw new ProviderError('PROVIDER_UNAVAILABLE', '源语言与目标语言相同，无法使用 Chrome 内置翻译', {
      provider: 'chrome',
    });
  }

  try {
    if (typeof factory.availability === 'function') {
      const availability = await factory.availability({ sourceLanguage, targetLanguage });
      if (availability === 'unavailable') {
        throw new ProviderError('PROVIDER_UNAVAILABLE', 'Chrome 内置翻译不支持当前语言对', { provider: 'chrome' });
      }
    }
    const translator = await factory.create({ sourceLanguage, targetLanguage });
    try {
      const result = await translator.translate(req.text);
      if (typeof result !== 'string' || !result.trim()) {
        throw new ProviderError('EMPTY_RESULT', 'Chrome 内置翻译返回了空译文', { provider: 'chrome' });
      }
      return result.trim();
    } finally {
      try {
        translator.destroy?.();
      } catch {
        // 忽略销毁异常
      }
    }
  } catch (error) {
    if (error instanceof ProviderError) throw error;
    const message = error instanceof Error ? error.message : String(error);
    throw new ProviderError('TRANSLATE_FAILED', `Chrome 内置翻译失败：${message}`, { provider: 'chrome' });
  }
}

/** ProviderFn 形式（供 background 在内容脚本侧调用时复用）。 */
export const chromeBuiltinProvider: ProviderFn = (req: ProviderRequest) => translateChromeBuiltin(req);
