<script setup lang="ts">
import { panel } from "./workspace";
import { watchEffect, watch, computed, onBeforeUnmount, onMounted, ref } from "vue";
import {
  capabilityKeys, limitKeys, parseAdminResource, parseAdminResourcePage, parseDeletedGroup, parseGroup, parseGroupPage, parseOverride, parseUser, parseUserPage, verifyAdminPublication,
  type AdminPublicationAction, type AdminResourceItem, type Capabilities, type Group, type Limits, type NullableCapabilities, type NullableLimits, type Override, type User
} from "./admin";
import type { PublicationManagement } from "./publications";
import { formatBytes, parseAdminStats, type AdminStats } from "./stats";
import UsageCards from "./UsageCards.vue";
import PublicationStats from './PublicationStats.vue';

const locale = ref(document.documentElement.lang === "en" ? "en" : "zh-CN");
const tab = ref("siteStats");
const tabs = ["siteStats", "users", "groups", "resources", "indexing"] as const;
watchEffect(() => {
  const settings = panel.value === "admin" && tab.value === "indexing";
  document.getElementById("listener-slot")!.hidden = !settings;
  if (!settings) window.dispatchEvent(new Event("gfs:leave-settings"));
});
const authenticated = ref(false);
const administrator = ref(false);
const loading = ref(false);
const busy = ref(false);
const failed = ref(false);
const statsFailed = ref(false);
const resourcesFailed = ref(false);
const blocked = ref(false);
let reconcile: (() => Promise<void>) | null = null;
const stats = ref<AdminStats | null>(null);
const indexing = ref<{ enabled: boolean; version: number } | null>(null);
const indexingFailed = ref(false);
const groups = ref<Group[]>([]);
const users = ref<User[]>([]);
const selectedUser = ref<User | null>(null);
const override = ref<Override | null>(null);
const resources = ref<AdminResourceItem[]>([]);
const resourcesMore = ref(false);
const resourcesBefore = ref<number | null>(null);
const revokeReasons = ref<Record<number, string>>({});
const priorPublications = new Map<number, PublicationManagement>();
const groupsMore = ref(false);
const usersMore = ref(false);
const groupsBefore = ref<number | null>(null);
const usersBefore = ref<number | null>(null);
const message = ref("");
const messageKind = ref<"error" | "success" | "">("");
const groupDrafts = ref<Record<number, { name: string; status: string; capabilities: Capabilities; numeric_limits: Limits }>>({});
const newGroup = ref(groupForm());
const newUser = ref({ username: "", password: "", group_id: "" });
const overrideDraft = ref(overrideForm());
let epoch = 0;
let statsRequest = 0;

const text = computed(() => locale.value === "en" ? {
  recycled: "Recycled", publish: "Publish for owner", hide: "Hide", unhide: "Unhide", rotate: "Rotate public ID", revoke: "Permanently revoke", reason: "Revocation reason", clearBlock: "Clear block only", clearPublish: "Clear block and publish a new generation", recheck: "Read current state", createUser: "New user",
  sequence: "05 / ADMINISTRATION", title: "People and policy", description: "Manage accounts, groups, and the policy overrides that shape their access.", refresh: "Refresh", loading: "Loading administration...", users: "Users", groups: "Groups", resources: "All resources", username: "Username", password: "Temporary password", group: "Group", create: "Create", active: "Active", disabled: "Disabled", enable: "Enable", disable: "Disable", move: "Move", save: "Save group", newGroup: "New group", name: "Name", status: "Status", delete: "Delete", system: "System group", policy: "Policy", override: "User override", chooseUser: "Choose a user to edit policy override.", saveOverride: "Save override", clearOverride: "Clear override", inherit: "Inherit", saved: "Saved.", empty: "Nothing here yet.", more: "Load older", error: "Administration data is unavailable.", conflict: "The data changed. Refresh and try again.", forbidden: "Administrator access is required.", siteStats: "Site totals", stored: "Stored", pending: "reserved", files: "files", transfer: "Monthly transfer", noPublication: "Not published", publication: "Published", unpublished: "Unpublished", hidden: "Hidden", blocked: "Blocked", indexing: "Search indexing", indexingHint: "Disabled by default. When enabled, the public catalog and current publications enter the sitemap; private Shares remain excluded.", indexingEnable: "Enable indexing", indexingDisable: "Disable indexing", indexingConfirm: "Allow search engines to index the public catalog?"
} : {
  recycled: "已回收", publish: "代所有者发布", hide: "隐藏", unhide: "解除隐藏", rotate: "轮换公开 ID", revoke: "永久撤销", reason: "撤销原因", clearBlock: "仅清除阻断", clearPublish: "清除阻断并发布新代次", recheck: "读取当前状态",
  sequence: "05 / 管理后台", title: "用户与策略", description: "管理账号、用户组，以及影响账号权限的单用户覆盖策略。", refresh: "刷新", loading: "正在读取管理数据...", users: "用户", groups: "用户组", resources: "全站资源", createUser: "创建用户", username: "用户名", password: "初始密码", group: "用户组", create: "创建", active: "有效", disabled: "已禁用", enable: "启用", disable: "禁用", move: "转移", save: "保存用户组", newGroup: "新建用户组", name: "名称", status: "状态", delete: "删除", system: "系统用户组", policy: "策略", override: "单用户覆盖", chooseUser: "选择一个用户编辑覆盖策略。", saveOverride: "保存覆盖策略", clearOverride: "清除覆盖", inherit: "继承", saved: "已保存。", empty: "暂无数据。", more: "加载更早内容", error: "暂时无法读取管理数据。", conflict: "数据已变化，请刷新后重试。", forbidden: "需要管理员权限。", siteStats: "全站统计", stored: "已存储", pending: "预留", files: "个文件", transfer: "本月流量", noPublication: "未发布", publication: "已发布", unpublished: "已取消公开", hidden: "已隐藏", blocked: "已阻断", indexing: "搜索引擎索引", indexingHint: "默认关闭。开启后公开目录及当前公开资源进入 sitemap；私密分享始终排除。", indexingEnable: "开启索引", indexingDisable: "关闭索引", indexingConfirm: "允许搜索引擎索引公开目录？"
});

const capabilityLabels = computed<Record<string, string>>(() => locale.value === "en" ? {
  can_login: "Sign in", can_upload_web: "Web upload", can_upload_api: "API upload", can_publish_public: "Public publishing",
  can_create_private_share: "Create Shares", can_share_folder: "Share folders", can_create_api_token: "API tokens"
} : {
  can_login: "登录", can_upload_web: "网页上传", can_upload_api: "API 上传", can_publish_public: "公开发布",
  can_create_private_share: "创建分享", can_share_folder: "分享文件夹", can_create_api_token: "API Token"
});
const limitLabels = computed<Record<string, string>>(() => locale.value === "en" ? {
  storage_quota_bytes: "Storage quota", max_file_size_bytes: "File size limit", max_file_count: "File count limit", monthly_egress_bytes: "Monthly transfer limit",
  download_bandwidth_bps: "Download bandwidth", max_share_lifetime_seconds: "Share lifetime", max_share_downloads: "Share downloads"
} : {
  storage_quota_bytes: "存储配额", max_file_size_bytes: "单文件上限", max_file_count: "文件数上限", monthly_egress_bytes: "月流量上限",
  download_bandwidth_bps: "下载带宽", max_share_lifetime_seconds: "分享期限", max_share_downloads: "分享次数"
});

function groupForm() {
  return { name: "", status: "active", capabilities: Object.fromEntries(capabilityKeys.map((key) => [key, true])) as Capabilities, numeric_limits: Object.fromEntries(limitKeys.map((key) => [key, 0])) as Limits };
}
function overrideForm() {
  return { capabilities: Object.fromEntries(capabilityKeys.map((key) => [key, ""])) as Record<string, string>, numeric_limits: Object.fromEntries(limitKeys.map((key) => [key, ""])) as Record<string, string> };
}
function cloneGroup(group: Group) { return { name: group.name, status: group.status, capabilities: { ...group.capabilities }, numeric_limits: { ...group.numeric_limits } }; }
function setStatus(kind: "error" | "success" | "", value: string) { messageKind.value = kind; message.value = value; }
function code(error: unknown): string { return error !== null && typeof error === "object" && "code" in error && typeof error.code === "string" ? error.code : ""; }
function setBusy(value: boolean) { busy.value = value; window.dispatchEvent(new CustomEvent("gfs:admin-busy", { detail: { busy: value } })); }
function clear() { tab.value = "siteStats"; epoch++; loading.value = false; setBusy(false); blocked.value = false; reconcile = null; statsFailed.value = false; resourcesFailed.value = false; indexingFailed.value = false; indexing.value = null; failed.value = false; stats.value = null; groups.value = []; users.value = []; resources.value = []; revokeReasons.value = {}; priorPublications.clear(); selectedUser.value = null; override.value = null; groupsMore.value = false; usersMore.value = false; resourcesMore.value = false; groupsBefore.value = null; usersBefore.value = null; resourcesBefore.value = null; groupDrafts.value = {}; newGroup.value = groupForm(); newUser.value = { username: "", password: "", group_id: "" }; overrideDraft.value = overrideForm(); setStatus("", ""); }
function parseIndexing(value: unknown): { enabled: boolean; version: number } { if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("invalid indexing setting"); const row = value as Record<string, unknown>; if (Object.keys(row).sort().join() !== "enabled,version" || typeof row.enabled !== "boolean" || !Number.isSafeInteger(row.version) || Number(row.version) <= 0) throw new Error("invalid indexing setting"); return { enabled: row.enabled, version: Number(row.version) }; }
async function readIndexing() { const next = parseIndexing(await sessionResponse(window.gfsAdminAPI.getIndexing())); indexing.value = next; indexingFailed.value = false; return next; }
async function loadIndexing() { try { await readIndexing(); } catch { indexing.value = null; indexingFailed.value = true; } }
async function toggleIndexing() { const before = indexing.value; if (!before || busy.value || blocked.value || !before.enabled && !window.confirm(text.value.indexingConfirm)) return; await mutate(async () => { const next = parseIndexing(await sessionResponse(window.gfsAdminAPI.setIndexing(!before.enabled, before.version))); if (next.enabled === before.enabled || next.version !== before.version + 1) throw new Error("invalid indexing response"); indexing.value = next; }, async () => { const next = await readIndexing(); if (next.enabled !== !before.enabled || next.version !== before.version + 1) throw new Error("indexing result uncertain"); }); }
function draft(group: Group) { return groupDrafts.value[group.id] ?? (groupDrafts.value[group.id] = cloneGroup(group)); }

async function load() {
  if (!authenticated.value || !administrator.value || loading.value || busy.value) return;
  const requestEpoch = epoch; loading.value = true; failed.value = false; resourcesFailed.value = false;
  try {
    const [groupResponse, userResponse, resourceResponse] = await Promise.all([
      window.gfsAdminAPI.listGroups(null), window.gfsAdminAPI.listUsers(null), window.gfsAdminAPI.listAdminResources(null).then((value) => parseAdminResourcePage(value)).catch(() => null)
    ]);
    const groupPage = parseGroupPage(groupResponse), userPage = parseUserPage(userResponse), resourcePage = resourceResponse;
    if (!authenticated.value || requestEpoch !== epoch) return;
    groups.value = groupPage.groups; users.value = userPage.users;
    resourcesFailed.value = !resourcePage;
    if (resourcePage) { resources.value = resourcePage.resources; rememberPublications(); resourcesMore.value = resourcePage.has_more; resourcesBefore.value = resourcePage.next_before_id; }
    groupsMore.value = groupPage.has_more; groupsBefore.value = groupPage.next_before_id;
    usersMore.value = userPage.has_more; usersBefore.value = userPage.next_before_id;
    groupDrafts.value = Object.fromEntries(groups.value.map((item) => [item.id, cloneGroup(item)]));
    if (selectedUser.value) await chooseUser(selectedUser.value);
    if (blocked.value && reconcile) { await reconcile(); if (requestEpoch === epoch) { blocked.value = false; reconcile = null; setStatus("success", text.value.saved); } }
  } catch { if (authenticated.value && requestEpoch === epoch) failed.value = true; }
  finally { if (requestEpoch === epoch) loading.value = false; }
}
async function loadResources() {
  if (!resourcesMore.value || loading.value || busy.value) return;
  const requestEpoch = epoch, beforeID = resourcesBefore.value; loading.value = true; failed.value = false;
  try { const page = parseAdminResourcePage(await window.gfsAdminAPI.listAdminResources(beforeID), beforeID); if (requestEpoch !== epoch) return; resources.value = [...resources.value, ...page.resources]; rememberPublications(); resourcesMore.value = page.has_more; resourcesBefore.value = page.next_before_id; resourcesFailed.value = false; }
  catch { if (requestEpoch === epoch) resourcesFailed.value = true; }
  finally { if (requestEpoch === epoch) loading.value = false; }
}
async function loadStats() {
  const requestEpoch = epoch, request = ++statsRequest; statsFailed.value = false;
  try { const next = parseAdminStats(await window.gfsAdminAPI.stats()); if (request === statsRequest && requestEpoch === epoch && administrator.value) stats.value = next; }
  catch { if (request === statsRequest && requestEpoch === epoch) { stats.value = null; statsFailed.value = true; } }
}
const statsRevision = ref(0);
function refresh() { statsRevision.value++; void load(); void loadStats(); void loadIndexing(); }
async function loadGroups() {
  if (!groupsMore.value || loading.value || busy.value) return;
  const requestEpoch = epoch, beforeID = groupsBefore.value; loading.value = true; failed.value = false;
  try { const page = parseGroupPage(await window.gfsAdminAPI.listGroups(beforeID), beforeID); if (requestEpoch !== epoch) return; groups.value = [...groups.value, ...page.groups]; groupsMore.value = page.has_more; groupsBefore.value = page.next_before_id; page.groups.forEach((item) => draft(item)); }
  catch { if (requestEpoch === epoch) failed.value = true; }
  finally { if (requestEpoch === epoch) loading.value = false; }
}
async function loadUsers() {
  if (!usersMore.value || loading.value || busy.value) return;
  const requestEpoch = epoch, beforeID = usersBefore.value; loading.value = true; failed.value = false;
  try { const page = parseUserPage(await window.gfsAdminAPI.listUsers(beforeID), beforeID); if (requestEpoch !== epoch) return; users.value = [...users.value, ...page.users]; usersMore.value = page.has_more; usersBefore.value = page.next_before_id; }
  catch { if (requestEpoch === epoch) failed.value = true; }
  finally { if (requestEpoch === epoch) loading.value = false; }
}
const bytes = (value: number) => formatBytes(value, locale.value);
function uncertain(error: unknown): boolean {
  const status = error !== null && typeof error === "object" && "status" in error ? Number(error.status) : 0;
  return ![400, 401, 403, 404, 409, 429].includes(status) || code(error) === "response_contract_mismatch";
}
function uncertainMessage() { return locale.value === "en" ? "Outcome uncertain. Do not repeat the operation. Refresh to verify; creation needs manual reconciliation before starting a new session." : "操作结果不确定，请勿重复提交。刷新复查；创建操作需人工核对后再开始新会话。"; }
async function sessionResponse(response: Promise<unknown>): Promise<unknown> {
  const requestEpoch = epoch;
  const result = await response;
  if (requestEpoch !== epoch || !administrator.value) throw new Error("stale administrator session");
  return result;
}
async function mutate(action: () => Promise<void>, recheck: (() => Promise<void>) | null = null) {
  if (!administrator.value || busy.value || loading.value || blocked.value) return;
  const requestEpoch = epoch;
  setBusy(true); failed.value = false; setStatus("", "");
  try { await action(); if (requestEpoch === epoch) setStatus("success", text.value.saved); }
  catch (error) {
    if (requestEpoch !== epoch || !administrator.value) return;
    if (uncertain(error)) {
      blocked.value = true; reconcile = recheck; setStatus("error", uncertainMessage());
      if (recheck) try { await recheck(); if (requestEpoch === epoch) { blocked.value = false; reconcile = null; setStatus("success", text.value.saved); } } catch { /* Keep writes blocked until a verified refresh. */ }
    } else setStatus("error", code(error) === "conflict" ? text.value.conflict : text.value.error);
  }
  finally { if (requestEpoch === epoch) setBusy(false); }
}
function applyGroup(result: Group) { groups.value = groups.value.map((item) => item.id === result.id ? result : item); groupDrafts.value[result.id] = cloneGroup(result); }
function applyUser(result: User) { users.value = users.value.map((item) => item.id === result.id ? result : item); if (selectedUser.value?.id === result.id) selectedUser.value = result; }
function rememberPublications() { for (const item of resources.value) if (item.publication_state.publication) priorPublications.set(item.resource.id, { ...item.publication_state.publication }); }
function applyResource(item: AdminResourceItem) { resources.value = resources.value.map((current) => current.resource.id === item.resource.id ? item : current); rememberPublications(); }
async function readResource(item: AdminResourceItem): Promise<AdminResourceItem> { return parseAdminResource(await sessionResponse(window.gfsAdminAPI.getAdminResource(item.resource.id)), item.resource.id, item.owner_user_id); }
async function refreshResource(item: AdminResourceItem) {
  if (busy.value || loading.value || blocked.value) return;
  const requestEpoch = epoch; loading.value = true;
  try { applyResource(await readResource(item)); resourcesFailed.value = false; }
  catch { if (requestEpoch === epoch) resourcesFailed.value = true; }
  finally { if (requestEpoch === epoch) loading.value = false; }
}
async function govern(item: AdminResourceItem, action: AdminPublicationAction) {
  if (busy.value || loading.value || blocked.value) return;
  const requestEpoch = epoch;
  const before = { ...item.publication_state, publication: item.publication_state.publication ? { ...item.publication_state.publication } : null, active_block: item.publication_state.active_block ? { ...item.publication_state.active_block } : null };
  const prior = priorPublications.get(item.resource.id) ?? null;
  const publisher = document.getElementById("account-name")?.textContent ?? "";
  const reason = revokeReasons.value[item.resource.id] ?? "";
  if (action === "revoke" && (!reason || [...reason].length > 1024 || reason.trim() !== reason || /\p{Cc}/u.test(reason))) { setStatus("error", text.value.reason); return; }
  const confirmation = { publish: text.value.publish, rotate: text.value.rotate, revoke: text.value.revoke, "clear-publish": text.value.clearPublish };
  if (action in confirmation) {
    const effect = locale.value === "en" ? action === "revoke" ? "The old URLs can never be restored." : action === "rotate" ? "Old URLs will stop working." : "This makes the resource publicly accessible." : action === "revoke" ? "旧链接将永久失效，不能恢复。" : action === "rotate" ? "旧链接将立即失效。" : "资源将可被匿名访问。";
    if (!window.confirm(`${confirmation[action as keyof typeof confirmation]}: ${item.resource.name}? ${effect}`)) return;
  }
  const verify = (value: unknown) => verifyAdminPublication(value, before, action, publisher, reason, prior);
  await mutate(async () => {
    try {
      const response = action === "publish" ? window.gfsAdminAPI.publishResource(item.resource.id) : action === "clear" || action === "clear-publish" ? window.gfsAdminAPI.clearPublicationBlock(item.resource.id, action === "clear-publish") : window.gfsAdminAPI.mutatePublication(before.publication!.id, action, reason);
      const next = verify(await sessionResponse(response));
      applyResource({ ...item, publication_state: next });
      delete revokeReasons.value[item.resource.id];
    } catch (error) {
      if (requestEpoch === epoch && code(error) === "conflict") try { applyResource(await readResource(item)); } catch { if (requestEpoch === epoch) resourcesFailed.value = true; }
      throw error;
    }
  }, async () => {
    const next = await readResource(item);
    if (action === "publish" || action === "clear-publish") { applyResource(next); throw new Error("new generation identity was not received; manual reconciliation required"); }
    verify(next.publication_state); applyResource(next); delete revokeReasons.value[item.resource.id];
  });
}
async function findUser(id: number): Promise<User> {
  let beforeID: number | null = null;
  while (administrator.value) { const page = parseUserPage(await sessionResponse(window.gfsAdminAPI.listUsers(beforeID)), beforeID); const user = page.users.find((item) => item.id === id); if (user) return user; if (!page.has_more || page.users.at(-1)!.id < id) break; beforeID = page.next_before_id; }
  throw new Error("user cannot be reconciled");
}
async function createGroup() { const input = { ...newGroup.value, capabilities: { ...newGroup.value.capabilities }, numeric_limits: { ...newGroup.value.numeric_limits } }; await mutate(async () => { const result = parseGroup(await sessionResponse(window.gfsAdminAPI.createGroup(input)), { ...input, status: input.status as Group["status"], system_key: null, policy_version: 1 }); groups.value = [result, ...groups.value.filter((item) => item.id !== result.id)]; groupDrafts.value[result.id] = cloneGroup(result); newGroup.value = groupForm(); }); }
async function saveGroup(group: Group) {
  const input = cloneGroup({ ...group, ...draft(group), status: draft(group).status as Group["status"] });
  const expected = { ...input, status: input.status as Group["status"], id: group.id, system_key: group.system_key, policy_version: group.policy_version + 1 };
  await mutate(async () => applyGroup(parseGroup(await sessionResponse(window.gfsAdminAPI.replaceGroup(group.id, { expected_policy_version: group.policy_version, ...input })), expected)), async () => applyGroup(parseGroup(await sessionResponse(window.gfsAdminAPI.getGroup(group.id)), expected)));
}
async function deleteGroup(group: Group) {
  if (group.system_key || blocked.value || !window.confirm(locale.value === "en" ? `Delete ${group.name}?` : `确定删除 ${group.name}？`)) return;
  const remove = () => { groups.value = groups.value.filter((item) => item.id !== group.id); };
  const requestEpoch = epoch;
  await mutate(async () => { parseDeletedGroup(await sessionResponse(window.gfsAdminAPI.deleteGroup(group.id)), group.id); remove(); }, async () => { try { await sessionResponse(window.gfsAdminAPI.getGroup(group.id)); } catch (error) { if (requestEpoch === epoch && code(error) === "not_found") { remove(); return; } throw error; } throw new Error("group still exists"); });
}
async function createUser() {
  const input = { username: newUser.value.username, password: newUser.value.password, group_id: Number(newUser.value.group_id) };
  newUser.value.password = "";
  await mutate(async () => { const result = parseUser(await sessionResponse(window.gfsAdminAPI.createUser(input)), { username: input.username, role: "user", status: "active", group: { id: input.group_id } }); users.value = [result, ...users.value.filter((item) => item.id !== result.id)]; newUser.value = { username: "", password: "", group_id: "" }; });
  input.password = "";
}
async function setUserStatus(user: User) {
  const status = user.status === "active" ? "disabled" : "active";
  const expected = { id: user.id, username: user.username, role: user.role, status, group: { id: user.group.id } } as const;
  await mutate(async () => applyUser(parseUser(await sessionResponse(window.gfsAdminAPI.setUserStatus(user.id, status)), expected)), async () => { const result = await findUser(user.id); applyUser(parseUser({ user: result }, expected)); });
}
async function setUserGroup(user: User, groupID: string) {
  if (!groupID || Number(groupID) === user.group.id) return;
  const expected = { id: user.id, username: user.username, role: user.role, status: user.status, group: { id: Number(groupID) } };
  await mutate(async () => applyUser(parseUser(await sessionResponse(window.gfsAdminAPI.setUserGroup(user.id, Number(groupID))), expected)), async () => { const result = await findUser(user.id); applyUser(parseUser({ user: result }, expected)); });
}
async function chooseUser(user: User) { const requestEpoch = epoch; selectedUser.value = user; override.value = null; try { const next = parseOverride(await window.gfsAdminAPI.getOverride(user.id), { user_id: user.id }); if (requestEpoch !== epoch || selectedUser.value?.id !== user.id) return; overrideDraft.value = overrideForm(); applyOverride(next); } catch { if (requestEpoch === epoch && selectedUser.value?.id === user.id) failed.value = true; } }
function applyOverride(next: Override) { if (selectedUser.value?.id !== next.user_id) return; override.value = next; capabilityKeys.forEach((key) => { overrideDraft.value.capabilities[key] = next.capabilities[key] === null ? "" : String(next.capabilities[key]); }); limitKeys.forEach((key) => { overrideDraft.value.numeric_limits[key] = next.numeric_limits[key] === null ? "" : String(next.numeric_limits[key]); }); }
async function saveOverride() {
  const user = selectedUser.value, current = override.value; if (!user || !current) return;
  const capabilities = Object.fromEntries(capabilityKeys.map((key) => [key, overrideDraft.value.capabilities[key] === "" ? null : overrideDraft.value.capabilities[key] === "true"])) as NullableCapabilities;
  const numeric_limits = Object.fromEntries(limitKeys.map((key) => [key, overrideDraft.value.numeric_limits[key] === "" ? null : Number(overrideDraft.value.numeric_limits[key])])) as NullableLimits;
  if (Object.values(numeric_limits).some((value) => value !== null && (!Number.isSafeInteger(value) || value < 0))) { setStatus("error", text.value.error); return; }
  const expected = { user_id: user.id, policy_version: current.policy_version + 1, capabilities, numeric_limits };
  await mutate(async () => applyOverride(parseOverride(await sessionResponse(window.gfsAdminAPI.replaceOverride(user.id, { expected_policy_version: current.policy_version, capabilities, numeric_limits })), expected)), async () => applyOverride(parseOverride(await sessionResponse(window.gfsAdminAPI.getOverride(user.id)), expected)));
}
async function clearOverride() {
  const user = selectedUser.value, current = override.value; if (!user || !current) return;
  const expected = { user_id: user.id, capabilities: Object.fromEntries(capabilityKeys.map((key) => [key, null])) as NullableCapabilities, numeric_limits: Object.fromEntries(limitKeys.map((key) => [key, null])) as NullableLimits };
  const check = (value: unknown) => { const next = parseOverride(value, expected); if (next.policy_version <= current.policy_version) throw new Error("override version did not advance"); applyOverride(next); };
  await mutate(async () => check(await sessionResponse(window.gfsAdminAPI.clearOverride(user.id))), async () => check(await sessionResponse(window.gfsAdminAPI.getOverride(user.id))));
}
function clearPassword() { newUser.value.password = ''; }
watch([panel, tab], clearPassword, { flush: 'sync' });
onMounted(() => window.addEventListener('pagehide', clearPassword));
onBeforeUnmount(() => window.removeEventListener('pagehide', clearPassword));
function onSession(event: Event) { const detail = (event as CustomEvent<{ authenticated?: boolean; role?: string }>).detail ?? {}; authenticated.value = Boolean(detail.authenticated); administrator.value = authenticated.value && detail.role === "admin"; clear(); if (administrator.value) refresh(); }
function onLocale(event: Event) { locale.value = (event as CustomEvent<{ locale?: string }>).detail?.locale === "en" ? "en" : "zh-CN"; }
onMounted(() => { window.addEventListener("gfs:session", onSession); window.addEventListener("gfs:locale", onLocale); const app = document.getElementById("app-view"); if (app?.hidden === false) { authenticated.value = true; administrator.value = document.body.dataset.role === "admin"; if (administrator.value) refresh(); } });
onBeforeUnmount(() => { clear(); window.removeEventListener("gfs:session", onSession); window.removeEventListener("gfs:locale", onLocale); });
</script>

<template>
  <section v-if="administrator" class="admin-panel" aria-labelledby="admin-title">
    <header class="admin-heading"><h2 id="admin-title">{{ locale === 'en' ? 'Administration' : '系统管理' }}</h2><button class="button button-quiet" type="button" :disabled="loading || busy" @click="refresh">{{ text.refresh }}</button></header>
    <p v-if="message" class="status-line" :class="{ error: messageKind === 'error' }" role="status">{{ message }}</p>
    <p v-if="failed" class="status-line error" role="alert">{{ text.error }}</p>
    <p v-if="statsFailed" class="status-line error" role="alert">{{ text.siteStats }}: {{ text.error }}</p>
    <p v-if="resourcesFailed" class="status-line error" role="alert">{{ text.resources }}: {{ text.error }}</p>
    <p v-if="indexingFailed" class="status-line error" role="alert">{{ text.indexing }}: {{ text.error }}</p>
    <p v-if="loading && !users.length && !groups.length" class="status-line" role="status">{{ text.loading }}</p>

    <nav class="resource-views admin-tabs" :aria-label="text.title">
      <button v-for="key in tabs" :key="key" class="button button-quiet" :data-tab="key" :aria-pressed="tab === key" @click="tab = key">{{ key === 'indexing' ? (locale === 'en' ? 'Settings' : '站点设置') : text[key] }}</button>
    </nav>
    <section v-if="stats" :hidden="tab !== 'siteStats'" class="admin-stats" :aria-label="text.siteStats">
      <UsageCards :stats="stats" :locale="locale" />
    </section>
    <PublicationStats v-if="panel === 'admin' && tab === 'siteStats'" :key="epoch" :revision="statsRevision" :locale="locale" />

    <fieldset class="admin-controls" :disabled="busy || loading || blocked">
    <legend class="sr-only">{{ text.title }}</legend>
    <section :hidden="tab !== 'indexing'" v-if="indexing" class="admin-card"><h3>{{ text.indexing }}</h3><p class="admin-note">{{ text.indexingHint }}</p><div class="admin-actions"><strong>{{ indexing.enabled ? text.active : text.disabled }}</strong><button class="button button-secondary" type="button" :disabled="busy || loading || blocked" @click="toggleIndexing">{{ indexing.enabled ? text.indexingDisable : text.indexingEnable }}</button></div></section>
    <div class="admin-grid" :hidden="tab !== 'users' && tab !== 'groups'">
      <details class="admin-card" :hidden="tab !== 'users'"><summary>＋ {{ text.createUser }}</summary><form class="admin-form" @submit.prevent="createUser"><label><span>{{ text.username }}</span><input v-model.trim="newUser.username" required maxlength="191"></label><label><span>{{ text.password }}</span><input v-model="newUser.password" type="password" required autocomplete="new-password"></label><label><span>{{ text.group }}</span><select v-model="newUser.group_id" required><option value="" disabled>{{ text.group }}</option><option v-for="group in groups" :key="group.id" :value="String(group.id)">{{ group.name }}</option></select></label><button class="button button-primary" type="submit" :disabled="busy || loading">{{ text.create }}</button></form></details>
      <details class="admin-card" :hidden="tab !== 'groups'"><summary>＋ {{ text.newGroup }}</summary><form class="admin-form" @submit.prevent="createGroup"><label><span>{{ text.name }}</span><input v-model.trim="newGroup.name" required maxlength="255"></label><label><span>{{ text.status }}</span><select v-model="newGroup.status"><option value="active">{{ text.active }}</option><option value="disabled">{{ text.disabled }}</option></select></label><div class="admin-policy"><label v-for="key in capabilityKeys" :key="key"><input v-model="newGroup.capabilities[key]" type="checkbox"><span>{{ capabilityLabels[key] }}</span></label></div><div class="admin-limits"><label v-for="key in limitKeys" :key="key"><span>{{ limitLabels[key] }}</span><input v-model.number="newGroup.numeric_limits[key]" type="number" min="0"></label></div><button class="button button-primary" type="submit" :disabled="busy || loading">{{ text.create }}</button></form></details>
    </div>

     <section :hidden="tab !== 'groups'" class="admin-card"><div class="admin-section-heading"><h3>{{ text.groups }}</h3><span>{{ groups.length }}</span></div><p v-if="!groups.length && !loading" class="admin-empty">{{ text.empty }}</p><ul class="admin-list"><li v-for="group in groups" :key="group.id"><form class="admin-group-row" @submit.prevent="saveGroup(group)"><div class="admin-identity"><strong>{{ group.name }}</strong><small>#{{ group.id }} · {{ group.system_key || text.policy }}</small></div><details><summary>{{ text.policy }}</summary><div class="admin-inline"><label><span>{{ text.name }}</span><input v-model.trim="draft(group).name" required maxlength="255"></label><label><span>{{ text.status }}</span><select v-model="draft(group).status"><option value="active">{{ text.active }}</option><option value="disabled">{{ text.disabled }}</option></select></label></div><div class="admin-policy"><label v-for="key in capabilityKeys" :key="key"><input v-model="draft(group).capabilities[key]" type="checkbox"><span>{{ capabilityLabels[key] }}</span></label></div><div class="admin-limits"><label v-for="key in limitKeys" :key="key"><span>{{ limitLabels[key] }}</span><input v-model.number="draft(group).numeric_limits[key]" type="number" min="0"></label></div><div class="admin-actions"><button class="button button-secondary" type="submit" :disabled="busy || loading">{{ text.save }}</button><button v-if="!group.system_key" class="button button-quiet" type="button" :disabled="busy || loading" @click="deleteGroup(group)">{{ text.delete }}</button><span v-else class="admin-note">{{ text.system }}</span></div></details></form></li></ul><button v-if="groupsMore" class="button button-secondary" type="button" :disabled="busy || loading" @click="loadGroups">{{ text.more }}</button></section>

    <section :hidden="tab !== 'resources'" class="admin-card admin-resources">
      <div class="admin-section-heading"><h3>{{ text.resources }}</h3><span>{{ resources.length }}</span></div><p v-if="!resources.length && !loading" class="admin-empty">{{ text.empty }}</p>
      <ul class="admin-list"><li v-for="item in resources" :key="item.resource.id" class="admin-resource-row" :data-resource-id="item.resource.id">
        <div class="admin-identity"><strong>{{ item.resource.name }}</strong><small>#{{ item.resource.id }} · {{ item.resource.type }} · owner #{{ item.owner_user_id }}</small></div>
        <div class="admin-resource-facts"><span>{{ item.resource.title || item.resource.description || "—" }}</span><span>{{ bytes(item.resource.size_bytes) }}</span><span>{{ item.resource.state === "active" ? text.active : text.recycled }}</span><span v-if="item.publication_state.active_block" class="admin-note">{{ text.blocked }}: {{ item.publication_state.active_block.reason }}</span><span v-else-if="item.publication_state.publication">{{ item.publication_state.publication.state === "active" ? text.publication : item.publication_state.publication.state === "hidden" ? text.hidden : text.unpublished }}</span><span v-else>{{ text.noPublication }}</span></div>
        <small v-if="item.publication_state.publication" class="admin-publication-id">Publication #{{ item.publication_state.publication.id }} · {{ item.publication_state.publication.publisher }} · {{ item.publication_state.publication.public_id }}</small>
        <div class="admin-actions">
          <button class="button button-quiet" type="button" data-govern="read" @click="refreshResource(item)">{{ text.recheck }}</button>
          <template v-if="item.publication_state.active_block"><button class="button button-secondary" type="button" data-govern="clear" @click="govern(item, 'clear')">{{ text.clearBlock }}</button><button v-if="item.resource.state === 'active'" class="button button-secondary" type="button" data-govern="clear-publish" @click="govern(item, 'clear-publish')">{{ text.clearPublish }}</button></template>
          <template v-else-if="item.resource.state === 'active'">
            <button v-if="!item.publication_state.publication" class="button button-secondary" type="button" data-govern="publish" @click="govern(item, 'publish')">{{ text.publish }}</button>
            <template v-else><button v-if="item.publication_state.publication.state === 'active'" class="button button-secondary" type="button" data-govern="hide" @click="govern(item, 'hide')">{{ text.hide }}</button><button v-if="item.publication_state.publication.state === 'hidden'" class="button button-secondary" type="button" data-govern="unhide" @click="govern(item, 'unhide')">{{ text.unhide }}</button><button v-if="item.publication_state.publication.state !== 'hidden'" class="button button-secondary" type="button" data-govern="rotate" @click="govern(item, 'rotate')">{{ text.rotate }}</button><form class="admin-revoke" @submit.prevent="govern(item, 'revoke')"><label><span>{{ text.reason }}</span><input v-model="revokeReasons[item.resource.id]" required maxlength="2048"></label><button class="button button-danger" type="submit" data-govern="revoke">{{ text.revoke }}</button></form></template>
          </template>
        </div>
      </li></ul><button v-if="resourcesMore" class="button button-secondary" type="button" :disabled="busy || loading" @click="loadResources">{{ text.more }}</button>
    </section>

     <section :hidden="tab !== 'users'" class="admin-card"><div class="admin-section-heading"><h3>{{ text.users }}</h3><span>{{ users.length }}</span></div><p v-if="!users.length && !loading" class="admin-empty">{{ text.empty }}</p><ul class="admin-list"><li v-for="user in users" :key="user.id" class="admin-user-row"><div class="admin-identity"><strong>{{ user.username }}</strong><small>#{{ user.id }} · {{ user.role }} · {{ user.status === 'active' ? text.active : text.disabled }}</small></div><div class="admin-inline"><label><span>{{ text.group }}</span><select :value="String(user.group.id)" :disabled="busy || loading" @change="setUserGroup(user, ($event.target as HTMLSelectElement).value)"><option v-for="group in groups" :key="group.id" :value="String(group.id)">{{ group.name }}</option></select></label><button class="button button-quiet" type="button" :disabled="busy || loading" @click="setUserStatus(user)">{{ user.status === 'active' ? text.disable : text.enable }}</button><button class="button button-secondary" type="button" :disabled="busy || loading" @click="chooseUser(user)">{{ text.override }}</button></div></li></ul><button v-if="usersMore" class="button button-secondary" type="button" :disabled="busy || loading" @click="loadUsers">{{ text.more }}</button></section>

    <section :hidden="tab !== 'users'" v-if="selectedUser && override" class="admin-card">
      <div class="admin-section-heading"><h3>{{ text.override }}: {{ selectedUser.username }}</h3><span>v{{ override.policy_version }}</span></div>
      <p class="admin-note">{{ locale === 'en' ? 'Inherited values follow the group. Overrides apply only to this account.' : '继承项随用户组策略变化，覆盖项只对该账号生效。' }}</p>
      <h4>{{ locale === 'en' ? 'Permissions' : '功能权限' }}</h4>
      <div class="admin-policy admin-override"><label v-for="key in capabilityKeys" :key="key"><span>{{ capabilityLabels[key] }}</span><select v-model="overrideDraft.capabilities[key]"><option value="">{{ text.inherit }}</option><option value="true">{{ text.active }}</option><option value="false">{{ text.disabled }}</option></select></label></div>
      <h4>{{ locale === 'en' ? 'Quotas and bandwidth' : '配额与带宽' }}</h4>
      <div class="admin-limits admin-override"><label v-for="key in limitKeys" :key="key"><span>{{ limitLabels[key] }}</span><input v-model="overrideDraft.numeric_limits[key]" type="number" min="0" :placeholder="text.inherit"></label></div>
      <div class="admin-actions"><button class="button button-primary" type="button" :disabled="busy || loading" @click="saveOverride">{{ text.saveOverride }}</button><button class="button button-quiet" type="button" :disabled="busy || loading" @click="clearOverride">{{ text.clearOverride }}</button></div>
    </section>
    </fieldset>
  </section>
</template>
