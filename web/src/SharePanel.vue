<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { panel } from "./workspace";
import { copyText } from "./linkTools";
import {
  parseShareCreation, parseSharePage, parseSharePolicy, parseShareRevocation,
  type ShareCreation, type ShareCreateInput, type ShareManagement, type SharePolicy, type ShareTargetType
} from "./shares";

interface ShareTarget { targetType: ShareTargetType; targetID: number; name: string | null }

const locale = ref(document.documentElement.lang === "en" ? "en" : "zh-CN");
const authenticated = ref(false);
const dialog = ref<HTMLDialogElement | null>(null);
const target = ref<ShareTarget | null>(null);
const policy = ref<SharePolicy | null>(null);
const shares = ref<ShareManagement[]>([]);
const visibleShares = computed(() => {
  const item = target.value;
  return item ? shares.value.filter(s => s.target_type === item.targetType && s.target_id === item.targetID) : shares.value;
});
const loading = ref(false);
const policyLoading = ref(false);
const busy = ref(false);
const hasMore = ref(false);
const nextBeforeID = ref<number | null>(null);
const expiry = ref("");
const maxDownloads = ref("");
const creation = ref<ShareCreation | null>(null);
const copied = ref<"" | "detail" | "download" | "failed">("");
const confirmingID = ref<number | null>(null);
const blockedIDs = ref<number[]>([]);
const createBlocked = ref(false);
const statusKind = ref<"" | "error" | "success" | "uncertain">("");
const statusMessage = ref("");
const capabilityPanel = ref<HTMLElement | null>(null);
let epoch = 0;

const text = computed(() => locale.value === "en" ? {
  sequence: "SHARE CONTROL", title: "Private shares", close: "Close share controls", resource: "Resource", folder: "Folder", root: "Root", targetID: "Target {id}",
  createTitle: "Issue a new link", expiry: "Expiry", downloads: "Maximum downloads", unlimited: "Leave blank for unlimited access.", limited: "Current policy requires 1 to {max} downloads.",
  create: "Create share", creating: "Creating...", denied: "Your current policy does not allow new private shares.", folderDenied: "Your current policy does not allow Folder shares.",
  expiryInvalid: "Choose a future expiry within the current policy limit.", downloadsInvalid: "Enter a positive download limit allowed by current policy.",
  once: "COPY NOW / SHOWN ONLY THIS TIME", detail: "Detail URL", direct: "Direct download URL", copy: "Copy", copied: "Copied", dismiss: "Hide URLs",
  issued: "All issued shares", refresh: "Refresh", loading: "Loading shares...", unavailable: "Share data is unavailable.", empty: "No shares have been issued.", more: "Load older shares",
  share: "Share #{id}", active: "Active", expired: "Expired", revoked: "Revoked", created: "Created", expires: "Expires", views: "Views", used: "Downloads", remaining: "Remaining", unlimitedValue: "Unlimited",
  revoke: "Revoke", confirm: "Confirm revoke", revoking: "Revoking...", createdOK: "Share created. Copy its URLs before closing this panel.", revokedOK: "Share revoked.",
  uncertainCreate: "The creation result is uncertain and its one-time URL cannot be recovered. Do not retry in this panel.", uncertainRevoke: "The revocation result could not be confirmed. Do not retry it automatically.", failed: "The Share request could not be completed."
} : {
  sequence: "分享控制", title: "私密分享", close: "关闭分享控制", resource: "资源", folder: "文件夹", root: "根目录", targetID: "目标 {id}",
  createTitle: "创建新链接", expiry: "有效期", downloads: "最大下载次数", unlimited: "留空表示不限次数。", limited: "当前策略要求填写 1 至 {max} 次。",
  create: "创建分享", creating: "正在创建...", denied: "当前策略不允许创建新的私密分享。", folderDenied: "当前策略不允许分享文件夹。",
  expiryInvalid: "请选择当前策略期限内的未来到期时间。", downloadsInvalid: "请输入当前策略允许的正整数下载次数。",
  once: "请立即复制 / 仅显示一次", detail: "详情地址", direct: "直接下载地址", copy: "复制", copied: "已复制", dismiss: "隐藏地址",
  issued: "全部已创建分享", refresh: "刷新", loading: "正在读取分享...", unavailable: "暂时无法读取分享。", empty: "尚未创建分享。", more: "加载更早的分享",
  share: "分享 #{id}", active: "有效", expired: "已到期", revoked: "已撤销", created: "创建于", expires: "到期于", views: "浏览", used: "已下载", remaining: "剩余", unlimitedValue: "不限",
  revoke: "撤销", confirm: "确认撤销", revoking: "正在撤销...", createdOK: "分享已创建。关闭此面板前请复制地址。", revokedOK: "分享已撤销。",
  uncertainCreate: "无法确认创建结果，且一次性地址无法恢复。请勿在当前面板重试。", uncertainRevoke: "无法确认撤销结果，请勿自动重试。", failed: "无法完成分享请求。"
});

function format(template: string, values: Record<string, string | number>): string {
  let value = template;
  for (const [key, replacement] of Object.entries(values)) value = value.replaceAll(`{${key}}`, String(replacement));
  return value;
}

function localDateInput(date: Date): string {
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 19);
}

function resetForm() {
  const limit = policy.value?.max_share_lifetime_seconds ?? 604800;
  const seconds = Math.min(604800, Math.max(1, limit - Math.min(5, Math.floor(limit / 2))));
  expiry.value = localDateInput(new Date(Date.now() + seconds * 1000));
  maxDownloads.value = policy.value?.max_share_downloads ? String(policy.value.max_share_downloads) : "";
}

function clearCapability() { creation.value = null; copied.value = ""; }
function setStatus(kind: typeof statusKind.value, message = "") { statusKind.value = kind; statusMessage.value = message; }
function errorStatus(error: unknown): number { return error !== null && typeof error === "object" && "status" in error && Number.isInteger(error.status) ? Number(error.status) : 0; }
function errorCode(error: unknown): string { return error !== null && typeof error === "object" && "code" in error && typeof error.code === "string" ? error.code : ""; }
function uncertain(error: unknown): boolean { return errorCode(error) !== "resource_mutation_busy" && ([0, 500, 502, 503, 504].includes(errorStatus(error)) || errorCode(error) === "response_contract_mismatch"); }

async function loadPolicy(requestEpoch: number) {
  policyLoading.value = true;
  try {
    const next = parseSharePolicy(await window.gfsShareAPI.policy());
    if (!authenticated.value || requestEpoch !== epoch || !target.value) return;
    policy.value = next;
    resetForm();
  } catch {
    if (authenticated.value && requestEpoch === epoch) setStatus("error", text.value.failed);
  } finally {
    if (requestEpoch === epoch) policyLoading.value = false;
  }
}

async function load(append = false): Promise<boolean> {
  if (!authenticated.value || loading.value) return false;
  const requestEpoch = epoch;
  const beforeID = append ? nextBeforeID.value : null;
  loading.value = true;
  if (!append) setStatus("", "");
  try {
    const page = parseSharePage(await window.gfsShareAPI.list(beforeID), beforeID);
    if (!authenticated.value || requestEpoch !== epoch) return false;
    if (append) {
      const ids = new Set(shares.value.map((share) => share.id));
      if (page.shares.some((share) => ids.has(share.id))) throw new Error("duplicate Share page");
      shares.value = [...shares.value, ...page.shares];
    } else shares.value = page.shares;
    hasMore.value = page.has_more;
    nextBeforeID.value = page.next_before_id;
    return true;
  } catch {
    if (authenticated.value && requestEpoch === epoch) setStatus("error", text.value.unavailable);
    return false;
  } finally {
    if (requestEpoch === epoch) loading.value = false;
  }
}

function validInput(): ShareCreateInput | null {
  if (!target.value || !policy.value) return null;
  const expires = new Date(expiry.value);
  const now = Date.now();
  if (!expiry.value || Number.isNaN(expires.getTime()) || expires.getTime() <= now || expires.getTime() > now + policy.value.max_share_lifetime_seconds * 1000) {
    setStatus("error", text.value.expiryInvalid);
    return null;
  }
  const maximum = policy.value.max_share_downloads;
  const downloads = maxDownloads.value === "" ? null : Number(maxDownloads.value);
  if (!(downloads === null && maximum === 0 || Number.isSafeInteger(downloads) && Number(downloads) > 0 && (maximum === 0 || Number(downloads) <= maximum))) {
    setStatus("error", text.value.downloadsInvalid);
    return null;
  }
  return { target_type: target.value.targetType, target_id: target.value.targetID, expires_at: expires.toISOString(), max_downloads: downloads };
}

async function createShare() {
  if (busy.value || loading.value || policyLoading.value || createBlocked.value || !policy.value?.can_create_private_share || target.value?.targetType === "folder" && !policy.value.can_share_folder) return;
  const input = validInput();
  if (!input) return;
  const requestEpoch = epoch;
  busy.value = true;
  clearCapability();
  setStatus("", "");
  try {
    const created = parseShareCreation(await window.gfsShareAPI.create(input), input);
    if (!authenticated.value || requestEpoch !== epoch || target.value?.targetID !== input.target_id || target.value.targetType !== input.target_type) return;
    creation.value = created;
    shares.value = [created.share, ...shares.value.filter((share) => share.id !== created.share.id)];
    resetForm();
    setStatus("success", text.value.createdOK);
    await nextTick();
    capabilityPanel.value?.focus();
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (uncertain(error)) { createBlocked.value = true; setStatus("uncertain", text.value.uncertainCreate); }
    else setStatus("error", text.value.failed);
  } finally {
    if (requestEpoch === epoch) busy.value = false;
  }
}

async function findShare(shareID: number, requestEpoch: number): Promise<ShareManagement | null> {
  let beforeID: number | null = null;
  while (authenticated.value && requestEpoch === epoch) {
    const page = parseSharePage(await window.gfsShareAPI.list(beforeID), beforeID);
    const found = page.shares.find((share) => share.id === shareID);
    if (found) return found;
    if (!page.has_more || page.shares.at(-1)!.id < shareID) return null;
    beforeID = page.next_before_id;
  }
  return null;
}

async function confirmedRevocation(shareID: number, requestEpoch: number) {
  if (!authenticated.value || requestEpoch !== epoch) return;
  confirmingID.value = null;
  if (creation.value?.share.id === shareID) clearCapability();
  const refreshed = await load(false);
  if (!authenticated.value || requestEpoch !== epoch) return;
  if (refreshed) setStatus("success", text.value.revokedOK);
  else {
    shares.value = shares.value.filter(item => item.id !== shareID);
    setStatus("error", `${text.value.revokedOK} ${text.value.unavailable}`);
  }
}

async function revoke(share: ShareManagement) {
  if (share.status === "revoked" || busy.value || loading.value || blockedIDs.value.includes(share.id)) return;
  if (confirmingID.value !== share.id) { confirmingID.value = share.id; return; }
  const requestEpoch = epoch;
  busy.value = true;
  setStatus("", "");
  try {
    parseShareRevocation(await window.gfsShareAPI.revoke(share.id), share.id);
    await confirmedRevocation(share.id, requestEpoch);
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (uncertain(error)) {
      try {
        const current = await findShare(share.id, requestEpoch);
        if (current?.status === "revoked") { await confirmedRevocation(share.id, requestEpoch); return; }
      } catch { /* Block the target below. */ }
      if (!authenticated.value || requestEpoch !== epoch) return;
      blockedIDs.value = [...new Set([...blockedIDs.value, share.id])];
      setStatus("uncertain", text.value.uncertainRevoke);
    } else setStatus("error", text.value.failed);
  } finally {
    if (requestEpoch === epoch) busy.value = false;
  }
}

async function copy(value: string, kind: "detail" | "download") {
  const current = creation.value;
  if (!current || !dialog.value?.open) return;
  const success = await copyText(value, dialog.value);
  if (creation.value === current) copied.value = success ? kind : "failed";
}

function stateLabel(state: ShareManagement["status"]): string { return state === "active" ? text.value.active : state === "expired" ? text.value.expired : text.value.revoked; }
function date(value: string): string { return new Date(value).toLocaleString(locale.value); }
function targetLabel(share: Pick<ShareManagement, "target_type" | "target_id">): string { return `${share.target_type === "resource" ? text.value.resource : text.value.folder} #${share.target_id}`; }

function clear(close = false) {
  epoch++;
  loading.value = false;
  policyLoading.value = false;
  busy.value = false;
  target.value = null;
  policy.value = null;
  shares.value = [];
  hasMore.value = false;
  nextBeforeID.value = null;
  confirmingID.value = null;
  blockedIDs.value = [];
  createBlocked.value = false;
  clearCapability();
  setStatus("", "");
  if (close && dialog.value?.open) dialog.value.close();
}

function close() { if (!busy.value) { dialog.value?.close(); clear(); } }
function onClose() { if (!dialog.value?.open && target.value) clear(); }
function onSession(event: Event) { authenticated.value = Boolean((event as CustomEvent<{ authenticated?: boolean }>).detail?.authenticated); clear(true); }
function onLocale(event: Event) { locale.value = (event as CustomEvent<{ locale?: string }>).detail?.locale === "en" ? "en" : "zh-CN"; }
function requestLocale(value: "zh-CN" | "en") { window.dispatchEvent(new CustomEvent("gfs:locale-request", { detail: { locale: value } })); }
function onPageHide() { clear(true); }
watch(panel, next => {
  confirmingID.value = null;
  if (next === 'shares' && authenticated.value && !busy.value) {
    clear(true);
    void load();
  }
});
function onOpen(event: Event) {
  if (busy.value) return;
  const detail = (event as CustomEvent<ShareTarget>).detail;
  if (!authenticated.value || !detail || detail.targetType !== "resource" && detail.targetType !== "folder" || !Number.isSafeInteger(detail.targetID) || detail.targetID <= 0 || !(detail.name === null || typeof detail.name === "string" && detail.name.length > 0)) return;
  clear();
  target.value = { targetType: detail.targetType, targetID: detail.targetID, name: detail.name };
  resetForm();
  const requestEpoch = epoch;
  dialog.value?.showModal();
  void loadPolicy(requestEpoch);
  void load(false);
}

onMounted(() => {
  window.addEventListener("gfs:session", onSession);
  window.addEventListener("gfs:locale", onLocale);
  window.addEventListener("gfs:share-open", onOpen);
  window.addEventListener("pagehide", onPageHide);
  window.addEventListener("pageshow", onPageHide);
  authenticated.value = document.getElementById("app-view")?.hidden === false;
});
onBeforeUnmount(() => {
  clear(true);
  window.removeEventListener("gfs:session", onSession);
  window.removeEventListener("gfs:locale", onLocale);
  window.removeEventListener("gfs:share-open", onOpen);
  window.removeEventListener("pagehide", onPageHide);
  window.removeEventListener("pageshow", onPageHide);
});
</script>

<template>
  <dialog ref="dialog" class="share-manager-dialog" aria-labelledby="share-manager-title" @close="onClose" @cancel="busy && $event.preventDefault()">
    <header class="share-manager-header">
      <div><p class="sequence">{{ text.sequence }}</p><h2 id="share-manager-title">{{ text.title }}</h2><p v-if="target" class="share-manager-target"><strong>{{ target.targetType === 'resource' ? text.resource : text.folder }}</strong> {{ target.name ?? text.root }} / {{ format(text.targetID, { id: target.targetID }) }}</p></div>
      <div class="share-manager-header-actions"><nav class="language-switcher language-switcher-inline" :aria-label="locale === 'en' ? 'Interface language' : '界面语言'"><button type="button" :aria-pressed="locale === 'zh-CN'" @click="requestLocale('zh-CN')">中文</button><button type="button" :aria-pressed="locale === 'en'" @click="requestLocale('en')">EN</button></nav><button class="icon-button" type="button" :aria-label="text.close" :disabled="busy" @click="close">{{ text.close }}</button></div>
    </header>

    <section v-if="target" class="share-manager-create" aria-labelledby="share-create-title">
      <h3 id="share-create-title">{{ text.createTitle }}</h3>
      <p>{{ locale === 'en' ? 'Anyone with the link can access this item within the limits below.' : '持有链接的人可在以下限制内访问此内容。' }}</p>
      <p v-if="policy && !policy.can_create_private_share" class="status-line error" role="status">{{ text.denied }}</p>
      <p v-else-if="policy && target?.targetType === 'folder' && !policy.can_share_folder" class="status-line error" role="status">{{ text.folderDenied }}</p>
      <form class="share-manager-form" @submit.prevent="createShare">
        <label><span>{{ text.expiry }}</span><input v-model="expiry" name="share-expiry" type="datetime-local" step="1" required></label>
        <label><span>{{ text.downloads }}</span><input v-model="maxDownloads" name="share-max-downloads" type="number" min="1" :max="policy?.max_share_downloads || undefined" step="1" inputmode="numeric"><small>{{ policy?.max_share_downloads ? format(text.limited, { max: policy.max_share_downloads }) : text.unlimited }}</small></label>
        <button class="button button-primary" type="submit" :disabled="busy || loading || policyLoading || createBlocked || !policy?.can_create_private_share || target?.targetType === 'folder' && !policy.can_share_folder">{{ busy && !confirmingID ? text.creating : text.create }}</button>
      </form>
      <p v-if="statusMessage" class="status-line" :class="{ error: statusKind === 'error' || statusKind === 'uncertain' }" :role="statusKind === 'error' ? 'alert' : 'status'">{{ statusMessage }}</p>
      <aside v-if="creation" ref="capabilityPanel" class="share-manager-capability" tabindex="-1" aria-live="polite">
        <p class="one-time-label">{{ text.once }}</p>
        <p v-if="copied === 'failed'" role="alert">{{ locale === 'en' ? 'Copy failed. Select the URL and copy manually.' : '复制失败，请选中地址手动复制。' }}</p>
        <div><strong>{{ text.detail }}</strong><output>{{ creation.detail_url }}</output><button class="button button-secondary" type="button" @click="copy(creation.detail_url, 'detail')">{{ copied === 'detail' ? text.copied : text.copy }}</button></div>
        <div v-if="creation.download_url"><strong>{{ text.direct }}</strong><output>{{ creation.download_url }}</output><button class="button button-secondary" type="button" @click="copy(creation.download_url!, 'download')">{{ copied === 'download' ? text.copied : text.copy }}</button></div>
        <button class="button button-quiet" type="button" @click="clearCapability">{{ text.dismiss }}</button>
      </aside>
    </section>

    <Teleport to="#shares-app" :disabled="!!target">
    <section class="share-manager-index" aria-labelledby="share-index-title">
      <div class="share-manager-index-heading"><h3 id="share-index-title">{{ target ? (locale === 'en' ? 'Links for this item' : '此项目的分享') : text.issued }}</h3><button class="button button-quiet" type="button" :disabled="loading || busy" @click="load(false)">{{ text.refresh }}</button></div>
      <p v-if="!target && statusMessage" class="status-line" :role="statusKind === 'error' ? 'alert' : 'status'">{{ statusMessage }}</p>
      <p v-if="loading && !shares.length" class="status-line" role="status">{{ text.loading }}</p>
      <p v-else-if="!visibleShares.length" class="share-manager-empty">{{ hasMore ? (locale === 'en' ? 'No matching links on loaded pages.' : '已加载的记录中没有匹配项。') : text.empty }}</p>
      <ul v-else class="share-manager-list" aria-live="polite">
        <li v-for="share in visibleShares" :key="share.id" :class="{ current: target }">
          <div class="share-manager-identity"><strong>{{ format(text.share, { id: share.id }) }}</strong><span>{{ targetLabel(share) }}</span><span class="share-manager-state" :data-state="share.status">{{ stateLabel(share.status) }}</span></div>
          <dl><div><dt>{{ text.created }}</dt><dd>{{ date(share.created_at) }}</dd></div><div><dt>{{ text.expires }}</dt><dd>{{ date(share.expires_at) }}</dd></div><div><dt>{{ text.views }}</dt><dd>{{ share.page_views }}</dd></div><div><dt>{{ text.used }}</dt><dd>{{ share.consumed_downloads }}</dd></div><div><dt>{{ text.remaining }}</dt><dd>{{ share.remaining_downloads ?? text.unlimitedValue }}</dd></div></dl>
          <button v-if="share.status !== 'revoked'" class="button button-danger" type="button" :disabled="busy || loading || blockedIDs.includes(share.id)" @click="revoke(share)">{{ busy && confirmingID === share.id ? text.revoking : confirmingID === share.id ? text.confirm : text.revoke }}</button>
        </li>
      </ul>
      <button v-if="hasMore" class="button button-secondary share-manager-more" type="button" :disabled="loading || busy" @click="load(true)">{{ text.more }}</button>
    </section>
    </Teleport>
  </dialog>
</template>
