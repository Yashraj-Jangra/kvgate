export interface Plan {
  model: string;
  gpu?: string;
  gpu_count?: number;
  tensor_parallel?: boolean;
  weight_dtype?: 'fp32' | 'fp16' | 'bf16' | 'int8' | 'int4' | 'fp8';
  kv_dtype?: 'fp16' | 'bf16' | 'int8' | 'fp8';
  max_model_len?: number;
  concurrency?: number;
  output_tokens?: number;
  prompt_tokens?: number;
  block_size?: number;
  overhead_gib?: number;
  overhead_pct?: number;
  max_vram_pct?: number;
  min_concurrency?: number;
  max_prompt_tokens?: number;
  max_vram_delta_pct?: number;
}
export interface Verdict {
  passed: boolean;
  peak_vram_gib: number;
  headroom_gib: number;
  overhead_gib: number;
  params_estimated: boolean;
  assumptions: string[];
}
export interface Page<T> {
  items: T[];
  total: number;
  offset: number;
  next_offset: number | null;
}
export interface Candidate { gpu: string; gpu_count: number; peak_gib: number }
export class APIError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message);
    this.name = 'APIError';
  }
}

export class Client {
  private readonly base: string;
  constructor(origin = 'http://127.0.0.1:8787', private readonly key?: string, private readonly timeoutMs = 15000) {
    const u = new URL(origin);
    const local = ['127.0.0.1', 'localhost', '[::1]'].includes(u.hostname);
    if (u.pathname !== '/' || u.username || u.password || u.search || u.hash ||
        !['https:', 'http:'].includes(u.protocol) || (key && !local && u.protocol !== 'https:')) {
      throw new Error('Use a trusted HTTP(S) origin and HTTPS for remote keys');
    }
    this.base = u.origin + '/api/v1/';
  }
  private async call<T>(path: string, data?: object): Promise<T> {
    const headers = new Headers();
    if (this.key) headers.set('Authorization', 'Bearer ' + this.key);
    if (data) headers.set('Content-Type', 'application/json');
    const res = await fetch(this.base + path, {
      headers, method: data ? 'POST' : 'GET', body: JSON.stringify(data),
      signal: AbortSignal.timeout(this.timeoutMs), redirect: 'error'
    });
    const result = await res.json().catch(() => null);
    if (!res.ok) throw new APIError(res.status, result?.error?.code ?? 'http',
      result?.error?.message ?? 'Unexpected HTTP response');
    if (result?.api_version !== 'v1') throw new APIError(res.status, 'version', 'Unsupported API version');
    return result.data as T;
  }
  health() { return this.call<{status: 'ok'}>('health'); }
  models(offset = 0, limit = 20) {
    return this.call<Page<{id: string; name: string; context: number; params_b: number | null}>>(
      'models?offset=' + offset + '&limit=' + limit);
  }
  hardware(offset = 0, limit = 20) {
    return this.call<Page<{id: string; name: string; vram_gib: number; note: string}>>(
      'hardware?offset=' + offset + '&limit=' + limit);
  }
  check(plan: Plan) { return this.call<Verdict>('check', {plan}); }
  diff(base: Plan, head: Plan) {
    return this.call<{passed: boolean; base: Verdict; head: Verdict; delta_peak_gib: number; delta_peak_pct: number}>(
      'diff', {base, head});
  }
  optimize(plan: Plan, options: {rank?: 'headroom' | 'capacity' | 'precision'; allow_int8?: boolean} = {}) {
    return this.call<{accepted: Candidate[] | null; rejected: Candidate[] | null; best?: Verdict; rank: string; notes: string}>(
      'optimize', {...options, plan});
  }
  simulate(plan: Plan, options: {seed?: number; requests?: number; steps?: number} = {}) {
    return this.call<{passed: boolean; requests: number; replay: {peak_gib: number; finished: number; rejected: number}}>(
      'simulate', {...options, plan});
  }
}
