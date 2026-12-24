import { describe, expect, it } from 'vitest';
import { CircuitBreaker } from '../src/shared/circuit';
import { PROVIDER_TIMEOUT_ABORT_REASON } from '../src/shared/translate';
import type { ProviderFn, ProviderRequest } from '../src/shared/translate';
import { ProviderError } from '../src/shared/types';

function request(signal?: AbortSignal): ProviderRequest {
  return { text: 'hello', from: 'auto', to: 'zh-Hans', signal };
}

const failing: ProviderFn = async () => {
  throw new ProviderError('HTTP_ERROR', 'boom', { provider: 'bing' });
};

describe('CircuitBreaker', () => {
  it('stays closed while the provider succeeds', async () => {
    const breaker = new CircuitBreaker({ now: () => 0 });
    const guarded = breaker.guard(async () => '你好');
    expect(await guarded(request())).toBe('你好');
    expect(breaker.getState()).toBe('closed');
  });

  it('opens after the threshold of consecutive failures and then fails fast', async () => {
    let now = 0;
    let calls = 0;
    const breaker = new CircuitBreaker({ failureThreshold: 3, cooldownMs: 60_000, providerId: 'bing', now: () => now });
    const guarded = breaker.guard(async () => {
      calls += 1;
      throw new ProviderError('HTTP_ERROR', 'boom', { provider: 'bing' });
    });
    for (let attempt = 0; attempt < 3; attempt += 1) {
      await expect(guarded(request())).rejects.toMatchObject({ code: 'HTTP_ERROR' });
      now += 1000;
    }
    expect(breaker.getState()).toBe('open');
    await expect(guarded(request())).rejects.toMatchObject({
      code: 'PROVIDER_UNAVAILABLE',
      provider: 'bing',
    });
    expect(calls).toBe(3);
  });

  it('counts only failures inside the window as consecutive', async () => {
    let now = 0;
    const breaker = new CircuitBreaker({ failureThreshold: 3, windowMs: 30_000, cooldownMs: 60_000, now: () => now });
    const guarded = breaker.guard(failing);
    await expect(guarded(request())).rejects.toMatchObject({ code: 'HTTP_ERROR' });
    await expect(guarded(request())).rejects.toMatchObject({ code: 'HTTP_ERROR' });
    // The next failure comes long after the window: the count starts over.
    now += 120_000;
    await expect(guarded(request())).rejects.toMatchObject({ code: 'HTTP_ERROR' });
    expect(breaker.getState()).toBe('closed');
  });

  it('lets one probe through after the cool-down and closes again when it succeeds', async () => {
    let now = 0;
    let healthy = false;
    const breaker = new CircuitBreaker({ failureThreshold: 1, cooldownMs: 60_000, now: () => now });
    const guarded = breaker.guard(async () => {
      if (!healthy) throw new ProviderError('HTTP_ERROR', 'boom', { provider: 'bing' });
      return '你好';
    });
    await expect(guarded(request())).rejects.toMatchObject({ code: 'HTTP_ERROR' });
    expect(breaker.getState()).toBe('open');

    now += 30_000;
    await expect(guarded(request())).rejects.toMatchObject({ code: 'PROVIDER_UNAVAILABLE' });

    now += 31_000;
    healthy = true;
    expect(await guarded(request())).toBe('你好');
    expect(breaker.getState()).toBe('closed');
  });

  it('re-opens when the probe fails', async () => {
    let now = 0;
    const breaker = new CircuitBreaker({ failureThreshold: 1, cooldownMs: 60_000, now: () => now });
    const guarded = breaker.guard(failing);
    await expect(guarded(request())).rejects.toMatchObject({ code: 'HTTP_ERROR' });
    now += 60_000;
    await expect(guarded(request())).rejects.toMatchObject({ code: 'HTTP_ERROR' });
    expect(breaker.getState()).toBe('open');
  });

  it('does not count a caller cancellation as a provider failure', async () => {
    const breaker = new CircuitBreaker({ failureThreshold: 1, now: () => 0 });
    const guarded = breaker.guard(failing);
    const cancelled = new AbortController();
    cancelled.abort();
    await expect(guarded(request(cancelled.signal))).rejects.toMatchObject({ code: 'HTTP_ERROR' });
    expect(breaker.getState()).toBe('closed');
  });

  it('counts a provider timeout as a failure', async () => {
    const breaker = new CircuitBreaker({ failureThreshold: 1, now: () => 0 });
    const guarded = breaker.guard(async () => {
      throw new ProviderError('ABORTED', '翻译已取消', { provider: 'bing' });
    });
    const timedOut = new AbortController();
    timedOut.abort(PROVIDER_TIMEOUT_ABORT_REASON);
    await expect(guarded(request(timedOut.signal))).rejects.toMatchObject({ code: 'ABORTED' });
    expect(breaker.getState()).toBe('open');
  });
});
