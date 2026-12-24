import {
  PROVIDER_BREAKER_COOLDOWN_MS,
  PROVIDER_BREAKER_FAILURES,
  PROVIDER_BREAKER_WINDOW_MS,
} from './constants';
import { PROVIDER_TIMEOUT_ABORT_REASON } from './translate';
import type { ProviderFn, ProviderRequest } from './translate';
import { ProviderError } from './types';
import type { ProviderId } from './types';

/**
 * 翻译源熔断器（v0.4.2）：某个翻译源连续失败（限流、宕机、挂起）时不再对每个段落重复请求。
 *
 * - closed（关闭）：正常调用；统计窗口内连续失败达到阈值后熔断，进入 open。
 * - open（打开）：不再调用翻译源，直接抛出 ProviderError('PROVIDER_UNAVAILABLE')；
 *   冷却时间过后放行一次探测，并进入 half-open。
 * - half-open（半开）：探测进行期间其他调用仍然快速失败；探测成功 → closed，
 *   探测失败 → 重新 open；探测被调用方取消 → 回到 open，下一次调用会立即重新探测。
 *
 * 调用方取消（signal 已中止，或翻译源返回 ABORTED）不算翻译源故障，不计入失败；
 * translate.ts 的超时中止（signal.reason 为 PROVIDER_TIMEOUT_ABORT_REASON）说明翻译源挂起，计入失败。
 * 时钟通过 now 注入，便于单元测试；实例本身不依赖任何浏览器 API。
 */

export type CircuitState = 'closed' | 'open' | 'half-open';

export interface CircuitBreakerOptions {
  /** 统计窗口内连续失败多少次后熔断，默认 3。 */
  failureThreshold?: number;
  /** 失败统计窗口（毫秒），默认 30 秒：与上一次失败的间隔超过窗口时重新计数。 */
  windowMs?: number;
  /** 熔断后的冷却时间（毫秒），默认 60 秒。 */
  cooldownMs?: number;
  /** 展示在错误信息中的翻译源名称，默认“翻译源”。 */
  label?: string;
  /** 写入 ProviderError.provider 的翻译源 id。 */
  providerId?: ProviderId;
  /** 注入的时钟（毫秒），默认 Date.now。 */
  now?: () => number;
}

export class CircuitBreaker {
  private state: CircuitState = 'closed';
  private failures = 0;
  private windowStartedAt = 0;
  private openedAt = 0;
  private readonly failureThreshold: number;
  private readonly windowMs: number;
  private readonly cooldownMs: number;
  private readonly label: string;
  private readonly providerId: ProviderId | undefined;
  private readonly now: () => number;

  constructor(options: CircuitBreakerOptions = {}) {
    this.failureThreshold = Math.max(1, Math.floor(options.failureThreshold ?? PROVIDER_BREAKER_FAILURES));
    this.windowMs = Math.max(0, options.windowMs ?? PROVIDER_BREAKER_WINDOW_MS);
    this.cooldownMs = Math.max(0, options.cooldownMs ?? PROVIDER_BREAKER_COOLDOWN_MS);
    this.label = options.label ?? '翻译源';
    this.providerId = options.providerId;
    this.now = options.now ?? Date.now;
  }

  getState(): CircuitState {
    return this.state;
  }

  /** 包一层翻译源，得到受熔断保护的 ProviderFn。 */
  guard(provider: ProviderFn): ProviderFn {
    return async (req: ProviderRequest) => {
      if (!this.allow()) {
        throw new ProviderError(
          'PROVIDER_UNAVAILABLE',
          `${this.label}暂时不可用（已连续失败 ${this.failureThreshold} 次，稍后自动重试）`,
          { provider: this.providerId },
        );
      }
      try {
        const text = await provider(req);
        this.recordSuccess();
        return text;
      } catch (error) {
        this.recordFailure(error, req.signal);
        throw error;
      }
    };
  }

  private allow(): boolean {
    if (this.state === 'closed') return true;
    if (this.state === 'open' && this.now() - this.openedAt >= this.cooldownMs) {
      // 冷却结束：放行这一次调用作为探测。
      this.state = 'half-open';
      return true;
    }
    return false;
  }

  private recordSuccess(): void {
    this.state = 'closed';
    this.failures = 0;
    this.windowStartedAt = 0;
  }

  private recordFailure(error: unknown, signal: AbortSignal | undefined): void {
    if (this.isCancelled(error, signal)) {
      // 调用方取消不算翻译源故障；半开状态下被取消的探测回到打开状态，下一次调用再探测。
      if (this.state === 'half-open') this.state = 'open';
      return;
    }
    if (this.state === 'half-open' || this.state === 'open') {
      this.trip();
      return;
    }
    const now = this.now();
    // 与上一次失败间隔超过统计窗口：不算连续失败，重新计数。
    if (this.failures > 0 && now - this.windowStartedAt > this.windowMs) this.failures = 0;
    if (this.failures === 0) this.windowStartedAt = now;
    this.failures += 1;
    if (this.failures >= this.failureThreshold) this.trip();
  }

  private trip(): void {
    this.state = 'open';
    this.openedAt = this.now();
    this.failures = 0;
    this.windowStartedAt = 0;
  }

  /** 是否为调用方取消导致的失败（不计入熔断统计）。 */
  private isCancelled(error: unknown, signal: AbortSignal | undefined): boolean {
    // 超时中止说明翻译源挂起，属于翻译源故障，计入失败。
    if (signal?.aborted === true && signal.reason === PROVIDER_TIMEOUT_ABORT_REASON) return false;
    return signal?.aborted === true || (error instanceof ProviderError && error.code === 'ABORTED');
  }
}
