<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { panel } from "./workspace";
import { copyText } from "./linkTools";
import { parseTokenCreation, parseTokenPage, parseTokenRevocation, tokenScopes, type APIToken, type TokenScope } from "./tokens";

const locale = ref(document.documentElement.lang === "en" ? "en" : "zh-CN");
const authenticated = ref(false);
const loading = ref(false);
const busy = ref(false);
const failed = ref(false);
const tokens = ref<APIToken[]>([]);
const hasMore = ref(false);
const nextBeforeID = ref<number | null>(null);
const name = ref("");
const expiry = ref("");
const selectedScopes = ref<TokenScope[]>(["upload:file"]);
const secret = ref("");
const creating = ref(false);
const confirmation = ref<HTMLDialogElement>();
let displayEpoch = 0;
const missedTokenID = ref<number | null>(null);
watch(panel, () => { onPageHide(); creating.value = false; confirmingID.value = null; }, { flush: "sync" });
const secretTokenID = ref<number | null>(null);
const copied = ref<boolean | null>(null);
const confirmingID = ref<number | null>(null);
const errorKind = ref<"general" | "scope" | "expiry" | "permission" | null>(null);
const secretPanel = ref<HTMLElement | null>(null);
let epoch = 0;

const text = computed(() => locale.value === "en" ? {
  sequence: "04 / API access", title: "Automation tokens", description: "Create scoped credentials for curl, PicGo, Typora, and other API clients.",
  refresh: "Refresh", loading: "Loading tokens...", loadMore: "Load older tokens", empty: "No API tokens yet.", error: "Token data is unavailable.",
  create: "Create token", name: "Token name", nameHint: "For example: PicGo on laptop", expiry: "Expires", scopes: "Permissions", creating: "Creating...",
  uploadFile: "Upload files", uploadImage: "Upload images", publishPublic: "Publish uploaded images", scopeRequired: "Select at least one permission.",
  expiryInvalid: "Choose a future expiry within 90 days.", secretTitle: "Copy now / shown only this time", copy: "Copy token", copied: "Copied", dismiss: "Hide token",
  active: "Active", revoked: "Revoked", expired: "Expired", neverUsed: "Never used", lastUsed: "Last used", created: "Created", expires: "Expires",
  revoke: "Revoke", confirmRevoke: "Confirm revoke", revoking: "Revoking...", permission: "Your current policy does not allow creating API tokens."
} : {
  sequence: "04 / API 访问", title: "自动化 Token", description: "为 curl、PicGo、Typora 和其他 API 客户端创建有限权限凭据。",
  refresh: "刷新", loading: "正在读取 Token...", loadMore: "加载更早的 Token", empty: "尚未创建 API Token。", error: "暂时无法读取 Token。",
  create: "创建 Token", name: "Token 名称", nameHint: "例如：笔记本上的 PicGo", expiry: "到期时间", scopes: "权限", creating: "正在创建...",
  uploadFile: "上传普通文件", uploadImage: "上传图片", publishPublic: "公开上传的图片", scopeRequired: "请至少选择一项权限。",
  expiryInvalid: "请选择未来 90 天内的到期时间。", secretTitle: "请立即复制 / 仅显示一次", copy: "复制 Token", copied: "已复制", dismiss: "隐藏 Token",
  active: "有效", revoked: "已撤销", expired: "已到期", neverUsed: "从未使用", lastUsed: "上次使用", created: "创建于", expires: "到期于",
  revoke: "撤销", confirmRevoke: "确认撤销", revoking: "正在撤销...", permission: "当前策略不允许创建 API Token。"
});

function localDateInput(date: Date): string {
  const offset = date.getTimezoneOffset() * 60000;
  return new Date(date.getTime() - offset).toISOString().slice(0, 16);
}

function resetForm() {
  name.value = "";
  selectedScopes.value = ["upload:file"];
  expiry.value = localDateInput(new Date(Date.now() + 30 * 86400000));
}

function clearSecret() {
  secret.value = "";
  secretTokenID.value = null;
  copied.value = null;
}

function clearAll() {
  missedTokenID.value = null;
  confirmation.value?.close();
  creating.value = false;
  epoch++;
  loading.value = false;
  setBusy(false);
  failed.value = false;
  errorKind.value = null;
  tokens.value = [];
  hasMore.value = false;
  nextBeforeID.value = null;
  confirmingID.value = null;
  clearSecret();
  resetForm();
}

function setBusy(value: boolean) {
  busy.value = value;
  window.dispatchEvent(new CustomEvent("gfs:token-busy", { detail: { busy: value } }));
}

function errorCode(error: unknown): string {
  return error !== null && typeof error === "object" && "code" in error && typeof error.code === "string" ? error.code : "";
}

async function load(append = false) {
  if (!authenticated.value || loading.value || busy.value) return;
  const requestEpoch = epoch;
  loading.value = true;
  failed.value = false;
  errorKind.value = null;
  try {
    const beforeID = append ? nextBeforeID.value : null;
    const page = parseTokenPage(await window.gfsTokenAPI.list(beforeID), beforeID);
    if (!authenticated.value || requestEpoch !== epoch) return;
    tokens.value = append ? [...tokens.value, ...page.tokens] : page.tokens;
    hasMore.value = page.has_more;
    nextBeforeID.value = page.next_before_id;
  } catch {
    if (authenticated.value && requestEpoch === epoch) failed.value = true;
  } finally {
    if (requestEpoch === epoch) loading.value = false;
  }
}

async function createToken() {
  if (!authenticated.value || panel.value !== 'token' || !creating.value || busy.value || loading.value) return;
  const requestDisplay = displayEpoch;
  if (selectedScopes.value.length === 0) {
    failed.value = true;
    errorKind.value = "scope";
    return;
  }
  const expires = new Date(expiry.value);
  const now = Date.now();
  if (Number.isNaN(expires.getTime()) || expires.getTime() <= now || expires.getTime() > now + 90 * 86400000) {
    failed.value = true;
    errorKind.value = "expiry";
    return;
  }
  const requestEpoch = epoch;
  setBusy(true);
  failed.value = false;
  errorKind.value = null;
  clearSecret();
  try {
    const created = parseTokenCreation(await window.gfsTokenAPI.create({ name: name.value, scopes: selectedScopes.value, expires_at: expires.toISOString() }));
    if (!authenticated.value || requestEpoch !== epoch) return;
    tokens.value = [created.token, ...tokens.value.filter((token) => token.id !== created.token.id)];
    creating.value = false;
    resetForm();
    if (requestDisplay !== displayEpoch) { missedTokenID.value = created.token.id; return; }
    secret.value = created.secret;
    secretTokenID.value = created.token.id;
    await nextTick();
    if (requestEpoch === epoch && requestDisplay === displayEpoch) secretPanel.value?.focus();
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    failed.value = true;
    if (errorCode(error) === "permission_denied") errorKind.value = "permission";
  } finally {
    if (requestEpoch === epoch) setBusy(false);
  }
}

async function revoke(token: APIToken, confirmed = false) {
  if (token.revoked_at || busy.value || loading.value) return;
  if (!confirmed) {
    confirmingID.value = token.id;
    confirmation.value?.showModal();
    return;
  }
  if (token.id !== confirmingID.value) return;
  confirmation.value?.close();
  const requestEpoch = epoch;
  setBusy(true);
  failed.value = false;
  errorKind.value = null;
  let reload = false;
  try {
    parseTokenRevocation(await window.gfsTokenAPI.revoke(token.id), token.id);
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (secretTokenID.value === token.id) clearSecret();
    confirmingID.value = null;
    reload = true;
  } catch {
    if (authenticated.value && requestEpoch === epoch) failed.value = true;
  } finally {
    if (requestEpoch === epoch) setBusy(false);
  }
  if (reload && authenticated.value && requestEpoch === epoch) await load();
}

async function copySecret() {
  if (!secret.value) return;
  const value = secret.value;
  const tokenID = secretTokenID.value;
  const success = await copyText(value);
  if (secret.value === value && secretTokenID.value === tokenID) copied.value = success;
}

function status(token: APIToken): string {
  if (token.revoked_at) return text.value.revoked;
  if (Date.parse(token.expires_at) <= Date.now()) return text.value.expired;
  return text.value.active;
}

function date(value: string | null): string {
  return value ? new Date(value).toLocaleString(locale.value) : text.value.neverUsed;
}

function scopeLabel(scope: TokenScope): string {
  return scope === "upload:file" ? text.value.uploadFile : scope === "upload:image" ? text.value.uploadImage : text.value.publishPublic;
}

function onSession(event: Event) {
  authenticated.value = Boolean((event as CustomEvent<{ authenticated?: boolean }>).detail?.authenticated);
  clearAll();
  if (authenticated.value) void load();
}

function onLocale(event: Event) {
  locale.value = (event as CustomEvent<{ locale?: string }>).detail?.locale === "en" ? "en" : "zh-CN";
}

function onPageHide() {
  displayEpoch++;
  clearSecret();
}

onMounted(() => {
  resetForm();
  window.addEventListener("gfs:session", onSession);
  window.addEventListener("gfs:locale", onLocale);
  window.addEventListener("pagehide", onPageHide);
  window.addEventListener("pageshow", onPageHide);
  if (document.getElementById("app-view")?.hidden === false) {
    authenticated.value = true;
    void load();
  }
});

onBeforeUnmount(() => {
  clearAll();
  window.removeEventListener("gfs:session", onSession);
  window.removeEventListener("gfs:locale", onLocale);
  window.removeEventListener("pagehide", onPageHide);
  window.removeEventListener("pageshow", onPageHide);
});
</script>

<template>
  <section class="token-panel" aria-labelledby="token-title">
    <header class="token-heading">
      <div>
        <p class="sequence">{{ text.sequence }}</p>
        <h2 id="token-title">{{ text.title }}</h2>
        <p>{{ text.description }}</p>
      </div>
      <button class="button button-quiet" type="button" :disabled="loading || busy" @click="load(false)">{{ text.refresh }}</button>
    </header>

    <button class="button button-secondary token-new" :disabled="busy" :aria-expanded="creating" @click="creating = !creating">＋ {{ text.create }}</button>
    <form class="token-form" :hidden="!creating" @submit.prevent="createToken">
      <label>
        <span>{{ text.name }}</span>
        <input v-model.trim="name" name="token-name" type="text" maxlength="255" :placeholder="text.nameHint" required>
      </label>
      <label>
        <span>{{ text.expiry }}</span>
        <input v-model="expiry" name="token-expiry" type="datetime-local" required>
      </label>
      <fieldset>
        <legend>{{ text.scopes }}</legend>
        <label v-for="scope in tokenScopes" :key="scope" class="token-scope">
          <input v-model="selectedScopes" type="checkbox" :value="scope">
          <span>{{ scopeLabel(scope) }}</span>
          <code>{{ scope }}</code>
        </label>
      </fieldset>
      <button class="button button-primary" type="submit" :disabled="busy || loading">{{ busy ? text.creating : text.create }}</button>
    </form>

    <p v-if="failed" class="status-line error" role="alert">{{ errorKind === "permission" ? text.permission : errorKind === "scope" ? text.scopeRequired : errorKind === "expiry" ? text.expiryInvalid : text.error }}</p>

    <aside v-if="secret" ref="secretPanel" class="token-secret" aria-labelledby="token-secret-title" role="status" aria-live="polite" tabindex="-1">
      <div>
        <p id="token-secret-title" class="one-time-label">{{ text.secretTitle }}</p>
        <output>{{ secret }}</output>
        <p v-if="copied === false" role="alert">{{ locale === 'en' ? 'Copy failed. Select the token and copy manually.' : '复制失败，请选中 Token 手动复制。' }}</p>
      </div>
      <div class="token-actions">
        <button class="button button-secondary" type="button" @click="copySecret">{{ copied ? text.copied : text.copy }}</button>
        <button class="button button-quiet" type="button" @click="clearSecret">{{ text.dismiss }}</button>
      </div>
    </aside>

    <p v-if="loading && tokens.length === 0" class="status-line" role="status">{{ text.loading }}</p>
    <p v-else-if="!loading && tokens.length === 0" class="token-empty">{{ text.empty }}</p>
    <ul v-else class="token-list" aria-live="polite">
      <li v-for="token in tokens" :key="token.id">
        <div class="token-name">
          <strong>{{ token.name }}</strong>
          <span :data-state="status(token)">{{ status(token) }}</span>
          <small v-if="token.id === missedTokenID && !token.revoked_at" role="status">{{ locale === 'en' ? 'Created after leaving this page. The secret cannot be shown again. Revoke this token if unused.' : '离开页面后已创建，密钥无法再次显示。若未使用，请撤销此 Token。' }}</small>
        </div>
        <div class="token-scopes"><code v-for="scope in token.scopes" :key="scope">{{ scope }}</code></div>
        <dl>
          <div><dt>{{ text.created }}</dt><dd>{{ date(token.created_at) }}</dd></div>
          <div><dt>{{ text.expires }}</dt><dd>{{ date(token.expires_at) }}</dd></div>
          <div><dt>{{ text.lastUsed }}</dt><dd>{{ date(token.last_used_at) }}</dd></div>
        </dl>
        <button v-if="!token.revoked_at" class="button button-quiet" type="button" :disabled="busy || loading" @click="revoke(token)">
          {{ busy && confirmingID === token.id ? text.revoking : confirmingID === token.id ? text.confirmRevoke : text.revoke }}
        </button>
      </li>
    </ul>
    <dialog ref="confirmation" class="danger-dialog" aria-labelledby="revoke-title" @close="confirmingID = null">
      <h3 id="revoke-title">{{ text.confirmRevoke }}</h3>
      <template v-for="token in tokens" :key="token.id">
        <template v-if="token.id === confirmingID">
          <strong>{{ token.name }}</strong>
          <p>{{ locale === 'en' ? 'Clients using this token will lose access.' : '使用此 Token 的客户端将失去访问权限。' }}</p>
          <button autofocus class="button button-quiet" @click="confirmation?.close()">{{ locale === 'en' ? 'Cancel' : '取消' }}</button>
          <button class="button button-danger" @click="revoke(token, true)">{{ text.confirmRevoke }}</button>
        </template>
      </template>
    </dialog>
    <button v-if="hasMore" class="button button-secondary token-more" type="button" :disabled="loading || busy" @click="load(true)">{{ text.loadMore }}</button>
  </section>
</template>
