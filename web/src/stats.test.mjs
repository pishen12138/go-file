import assert from "node:assert/strict";
import test from "node:test";
import { formatBytes, parseAdminStats, parsePublicationStats, parseUsageStats, usagePercent } from "./stats.ts";

test('UTC windows reject gaps, untrusted rankings and impossible counts', () => {
  const daily = Array.from({length: 7}, (_,i) => ({date: new Date(Date.UTC(2024,1,25+i)).toISOString().slice(0,10), views: i, downloads: 0}));
  const entry = {publication_id: 3, name: 'notes.txt', views: 2, downloads: 0};
  const stats = {as_of_utc:'2024-03-02T00:00:00Z',has_history:true,daily,top:[entry]};
  assert.equal(parsePublicationStats(stats,7),stats);
  for (const patch of [{daily: daily.toReversed()}, {has_history:false}, {top:[entry,entry]}, {top:[{...entry, downloads:1}]}, {top:[{...entry,url:'private'}]}]) {
    assert.throws(() => parsePublicationStats({...stats,...patch},7));
  }
  assert.throws(() => parsePublicationStats(stats,30));
});

const valid = {
  storage: { committed_bytes: 1024, reserved_bytes: 512, limit_bytes: 4096, committed_count: 1, reserved_count: 1, limit_count: 4 },
  monthly_egress: { period_start_utc: "2026-09-01T00:00:00Z", period_end_utc: "2026-10-01T00:00:00Z", committed_bytes: 10, reserved_bytes: 2, limit_bytes: 100 },
  effective_download_bandwidth_bps: 2048
};

test("validates and formats usage", () => {
  assert.equal(parseUsageStats(valid), valid);
  assert.equal(usagePercent(1024, 512, 4096), 38);
  assert.equal(usagePercent(1, 0, 0), null);
  assert.equal(formatBytes(1536, "en"), "1.5 KiB");
});

test("rejects malformed usage", () => {
  assert.throws(() => parseUsageStats({ ...valid, storage: { ...valid.storage, committed_bytes: -1 } }), /invalid usage response/);
});

test("parses exact site-wide administrator stats", () => {
  const stats = {
    storage: { committed_bytes: 2048, reserved_bytes: 512, committed_count: 3, reserved_count: 1 },
    monthly_egress: { period_start_utc: "2026-09-01T00:00:00Z", period_end_utc: "2026-10-01T00:00:00Z", committed_bytes: 100, reserved_bytes: 20 }
  };
  assert.equal(parseAdminStats(stats).storage.committed_count, 3);
  assert.throws(() => parseAdminStats({ ...stats, storage: { ...stats.storage, limit_bytes: 0 } }), /invalid admin stats/);
  assert.throws(() => parseAdminStats({ ...stats, monthly_egress: { ...stats.monthly_egress, period_end_utc: "2026-08-01T00:00:00Z" } }), /invalid admin stats/);
});
