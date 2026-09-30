export interface UsageBucket {
  committed_bytes: number;
  reserved_bytes: number;
  limit_bytes: number;
}

export interface StorageUsage extends UsageBucket {
  committed_count: number;
  reserved_count: number;
  limit_count: number;
}

export interface UsageStats {
  storage: StorageUsage;
  monthly_egress: UsageBucket & {
    period_start_utc: string;
    period_end_utc: string;
  };
  effective_download_bandwidth_bps: number;
}

export interface AdminStats {
  storage: {
    committed_bytes: number;
    reserved_bytes: number;
    committed_count: number;
    reserved_count: number;
  };
  monthly_egress: {
    period_start_utc: string;
    period_end_utc: string;
    committed_bytes: number;
    reserved_bytes: number;
  };
}

function isNonnegativeInteger(value: unknown): value is number {
  return Number.isSafeInteger(value) && Number(value) >= 0;
}

function record(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
}

function exact(value: Record<string, unknown>, keys: string[]): boolean {
  const actual = Object.keys(value).sort(), expected = [...keys].sort();
  return actual.length === expected.length && actual.every((key, index) => key === expected[index]);
}

function timestamp(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(value);
  const date = new Date(value);
  return Boolean(match) && !Number.isNaN(date.getTime()) && date.getUTCFullYear() === Number(match?.[1]) &&
    date.getUTCMonth() + 1 === Number(match?.[2]) && date.getUTCDate() === Number(match?.[3]) &&
    date.getUTCHours() === Number(match?.[4]) && date.getUTCMinutes() === Number(match?.[5]) && date.getUTCSeconds() === Number(match?.[6]);
}

export function parseUsageStats(value: unknown): UsageStats {
  const stats = value as Partial<UsageStats> | null;
  const storage = stats?.storage as Partial<StorageUsage> | undefined;
  const egress = stats?.monthly_egress as Partial<UsageStats["monthly_egress"]> | undefined;
  const storageValues = [storage?.committed_bytes, storage?.reserved_bytes, storage?.limit_bytes, storage?.committed_count, storage?.reserved_count, storage?.limit_count];
  const egressValues = [egress?.committed_bytes, egress?.reserved_bytes, egress?.limit_bytes];
  if (!storage || !egress || !storageValues.every(isNonnegativeInteger) || !egressValues.every(isNonnegativeInteger) ||
      !isNonnegativeInteger(stats?.effective_download_bandwidth_bps) || typeof egress.period_start_utc !== "string" || typeof egress.period_end_utc !== "string") {
    throw new Error("invalid usage response");
  }
  return stats as UsageStats;
}

export function parseAdminStats(value: unknown): AdminStats {
  const stats = record(value), storage = record(stats?.storage), egress = record(stats?.monthly_egress);
  if (!stats || !exact(stats, ["storage", "monthly_egress"]) || !storage ||
      !exact(storage, ["committed_bytes", "reserved_bytes", "committed_count", "reserved_count"]) ||
      !Object.values(storage).every(isNonnegativeInteger) || !egress ||
      !exact(egress, ["period_start_utc", "period_end_utc", "committed_bytes", "reserved_bytes"]) ||
      !isNonnegativeInteger(egress.committed_bytes) || !isNonnegativeInteger(egress.reserved_bytes) ||
      !timestamp(egress.period_start_utc) || !timestamp(egress.period_end_utc) ||
      Date.parse(egress.period_start_utc) >= Date.parse(egress.period_end_utc)) throw new Error("invalid admin stats response");
  return stats as unknown as AdminStats;
}

export function usagePercent(committed: number, reserved: number, limit: number): number | null {
  if (limit === 0) return null;
  return Math.min(100, Math.round(((committed + reserved) / limit) * 100));
}

export function formatBytes(value: number, locale: string): string {
  if (value < 1024) return `${value} B`;
  const units = ["KiB", "MiB", "GiB", "TiB"];
  let amount = value;
  let unit = -1;
  do {
    amount /= 1024;
    unit += 1;
  } while (amount >= 1024 && unit < units.length - 1);
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(amount)} ${units[unit]}`;
}
