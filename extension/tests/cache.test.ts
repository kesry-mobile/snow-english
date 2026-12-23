import { afterEach, describe, expect, it } from 'vitest';
import { TRANSLATE_CACHE_VERSION } from '../src/shared/constants';
import { cleanupLegacyTranslateCache, getTranslateCache } from '../src/shared/storage';

interface ChromeStub {
  storage: {
    local: {
      get(key: string): Promise<Record<string, unknown>>;
      set(items: Record<string, unknown>): Promise<void>;
      remove(key: string): Promise<void>;
    };
  };
}

const originalChrome = (globalThis as unknown as { chrome?: unknown }).chrome;

function installChrome(store: Record<string, unknown>): void {
  const stub: ChromeStub = {
    storage: {
      local: {
        async get(key: string): Promise<Record<string, unknown>> {
          return { [key]: store[key] };
        },
        async set(items: Record<string, unknown>): Promise<void> {
          Object.assign(store, items);
        },
        async remove(key: string): Promise<void> {
          delete store[key];
        },
      },
    },
  };
  (globalThis as unknown as { chrome: unknown }).chrome = stub;
}

afterEach(() => {
  if (originalChrome === undefined) {
    delete (globalThis as unknown as { chrome?: unknown }).chrome;
  } else {
    (globalThis as unknown as { chrome: unknown }).chrome = originalChrome;
  }
});

describe('translateCache migration', () => {
  it('ignores legacy keys when reading and removes them during cleanup', async () => {
    const now = Date.now();
    const v5Key = `${TRANSLATE_CACHE_VERSION}\u0000bing\u0000zh-Hans\u0000configuration`;
    const v4Key = 'v4\u0000auto\u0000zh-Hans\u0000configuration';
    const v3Key = 'v3\u0000auto\u0000zh-Hans\u0000configuration';
    const v2Key = 'v2\u0000auto\u0000zh-Hans\u0000configuration';
    const v1Key = 'auto\u0000zh-Hans\u0000configuration';
    const store: Record<string, unknown> = {
      translateCache: {
        [v1Key]: { t: '和', ts: now },
        [v2Key]: { t: '和', ts: now },
        [v3Key]: { t: '组态', ts: now },
        [v4Key]: { t: '组态', ts: now },
        [v5Key]: { t: 'n. 配置; 布局，构造', ts: now },
      },
    };
    installChrome(store);

    const filtered = await getTranslateCache();
    expect(Object.keys(filtered)).toEqual([v5Key]);
    expect(filtered[v5Key].t).toBe('n. 配置; 布局，构造');

    await cleanupLegacyTranslateCache();
    const cleaned = store.translateCache as Record<string, { t: string; ts: number }>;
    expect(Object.keys(cleaned)).toEqual([v5Key]);
    expect(cleaned[v5Key].t).toBe('n. 配置; 布局，构造');
  });

  it('leaves an already-clean v5 cache untouched', async () => {
    const now = Date.now();
    const v5Key = `${TRANSLATE_CACHE_VERSION}\u0000bing\u0000zh-Hans\u0000hello world`;
    const store: Record<string, unknown> = {
      translateCache: { [v5Key]: { t: '你好 世界', ts: now } },
    };
    installChrome(store);

    await cleanupLegacyTranslateCache();
    const cleaned = store.translateCache as Record<string, { t: string; ts: number }>;
    expect(Object.keys(cleaned)).toEqual([v5Key]);
  });
});
