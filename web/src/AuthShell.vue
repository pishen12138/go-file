<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from "vue";

const setupBusy = ref(false), setupLocked = ref(false), rechecking = ref(false), loginBusy = ref(false);
const setupButton = ref<HTMLButtonElement | null>(null), loginButton = ref<HTMLButtonElement | null>(null);
const setupUsername = ref<HTMLInputElement | null>(null), setupPassword = ref<HTMLInputElement | null>(null);
const setupConfirm = ref<HTMLInputElement | null>(null), setupToken = ref<HTMLInputElement | null>(null);
const username = ref<HTMLInputElement | null>(null), password = ref<HTMLInputElement | null>(null);
const setupView = ref<HTMLElement | null>(null), loginView = ref<HTMLElement | null>(null);
const view = ref<"setup" | "login" | "app" | "public" | "loading">("loading");
function logout() { void window.gfsAuthAPI.logout(); }
function onView(event: Event) {
  const next = (event as CustomEvent<{ view?: typeof view.value }>).detail?.view;
  if (!next || !["setup", "login", "app", "public"].includes(next)) return;
  view.value = next;
  const loading = document.getElementById("setup-loading"), workspace = document.getElementById("app-view");
  if (loading) loading.hidden = true;
  if (setupView.value) setupView.value.hidden = next !== "setup";
  if (loginView.value) loginView.value.hidden = next !== "login";
  if (workspace) workspace.hidden = next !== "app";
  if (password.value) password.value.value = "";
}
onMounted(() => {
  window.addEventListener("gfs:auth-view", onView);
});
onBeforeUnmount(() => {
  window.removeEventListener("gfs:auth-view", onView);
});
function clearSetup() {
  for (const field of [setupUsername, setupPassword, setupConfirm, setupToken]) if (field.value) field.value.value = "";
}
async function recheckSetup() {
  if (rechecking.value) return;
  rechecking.value = true;
  try {
    const result = await window.gfsAuthAPI.setupStatus() as { installed?: unknown; setup_available?: unknown };
    if (result?.installed === true && typeof result.setup_available === "boolean") {
      clearSetup();
      window.gfsAuthAPI.showLogin("setup.complete", "success");
    } else window.gfsAuthAPI.status("setup", "setup.uncertain", "error");
  } catch { window.gfsAuthAPI.status("setup", "setup.uncertain", "error"); }
  finally { rechecking.value = false; }
}
async function submitSetup() {
  if (setupBusy.value || setupLocked.value) return;
  if (setupPassword.value!.value !== setupConfirm.value!.value) {
    window.gfsAuthAPI.status("setup", "setup.passwordMismatch", "error"); setupConfirm.value?.focus(); return;
  }
  if (!/^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(setupToken.value!.value)) {
    window.gfsAuthAPI.status("setup", "setup.invalidToken", "error"); setupToken.value?.focus(); return;
  }
  setupBusy.value = true;
  await nextTick();
  if (setupButton.value) setupButton.value.textContent = window.gfsAuthAPI.translate("setup.creatingButton");
  window.gfsAuthAPI.status("setup", "setup.initializing");
  try {
    await window.gfsAuthAPI.bootstrap(setupUsername.value!.value, setupPassword.value!.value, setupToken.value!.value);
    clearSetup(); window.gfsAuthAPI.showLogin("setup.complete", "success");
  } catch (error) {
    if (window.gfsAuthAPI.conflict(error)) {
      clearSetup(); window.gfsAuthAPI.showLogin("setup.alreadyComplete", "error");
    } else {
      window.gfsAuthAPI.error("setup", error);
      if (window.gfsAuthAPI.uncertain(error)) {
        setupLocked.value = true;
        window.gfsAuthAPI.status("setup", "setup.uncertain", "error");
        await nextTick(); await recheckSetup();
      }
    }
  } finally {
    for (const field of [setupPassword, setupConfirm, setupToken]) if (field.value) field.value.value = "";
    setupBusy.value = false;
    await nextTick();
    if (setupButton.value) setupButton.value.textContent = window.gfsAuthAPI.translate("setup.createButton");
  }
}
async function submitLogin() {
  if (loginBusy.value) return;
  loginBusy.value = true;
  await nextTick();
  if (loginButton.value) loginButton.value.textContent = window.gfsAuthAPI.translate("login.signingInButton");
  window.gfsAuthAPI.status("login", "login.starting");
  try { await window.gfsAuthAPI.login(username.value!.value, password.value!.value); }
  catch (error) { window.gfsAuthAPI.error("login", error); }
  finally {
    if (password.value) password.value.value = "";
    loginBusy.value = false;
    await nextTick();
    if (loginButton.value) loginButton.value.textContent = window.gfsAuthAPI.translate("login.button");
  }
}
</script>

<template>
  <Teleport to=".account-block">
    <button id="logout-button" class="button button-quiet" type="button" data-i18n="account.logout" @click="logout">退出登录</button>
  </Teleport>
  <main id="setup-view" ref="setupView" class="setup-shell" :hidden="view !== 'setup'">
    <section class="setup-aside" aria-labelledby="setup-title">
      <div class="brand-lockup"><span class="brand-mark" aria-hidden="true">GFS</span><span class="brand-name" data-i18n="brand.name">文件中转台</span></div>
      <div class="setup-statement"><p class="eyebrow" data-i18n="setup.eyebrow">一次性初始化</p><h1 id="setup-title"><span data-i18n="setup.titleLine1">创建首个</span><br><span data-i18n="setup.titleLine2">管理空间</span></h1><p data-i18n="setup.description">创建初始管理员账户。数据库、监听器、TLS、代理和密钥设置仍由运维人员控制。</p></div>
      <ol class="setup-steps" aria-label="初始化进度" data-i18n-aria-label="setup.progressLabel"><li class="active"><span>01</span> <span data-i18n="setup.progressAdmin">管理员</span></li><li><span>02</span> <span data-i18n="setup.progressLogin">登录</span></li></ol>
    </section>
    <section class="setup-card" aria-labelledby="setup-form-title">
      <div><p class="sequence" data-i18n="setup.sequence">01 / 管理员</p><h2 id="setup-form-title" data-i18n="setup.formTitle">初始化访问权限</h2><p class="muted" data-i18n="setup.help">使用运行中进程直接提供的一次性初始化令牌。</p></div>
      <form id="setup-form" class="stacked-form" @submit.prevent="submitSetup">
        <label for="setup-username" data-i18n="setup.username">管理员用户名</label><input id="setup-username" ref="setupUsername" type="text" autocomplete="username" autocapitalize="none" spellcheck="false" required>
        <label for="setup-password" data-i18n="common.password">密码</label><input id="setup-password" ref="setupPassword" type="password" autocomplete="new-password" required>
        <label for="setup-password-confirm" data-i18n="setup.confirmPassword">确认密码</label><input id="setup-password-confirm" ref="setupConfirm" type="password" autocomplete="new-password" required>
        <label for="setup-token" data-i18n="setup.token">初始化令牌</label><input id="setup-token" ref="setupToken" type="password" autocomplete="off" autocapitalize="none" spellcheck="false" inputmode="text" required>
        <p class="field-hint" data-i18n="setup.tokenHint">43 个字符，使用规范的无填充 base64url 格式。</p>
        <button id="setup-button" ref="setupButton" class="button button-primary button-wide" type="submit" :disabled="setupBusy || setupLocked" data-i18n="setup.createButton">创建管理员</button>
      </form>
      <p id="setup-status" class="status-line" role="status" aria-live="polite"></p>
      <button id="setup-recheck" class="button button-secondary" type="button" :hidden="!setupLocked" :disabled="rechecking" data-i18n="setup.recheck" @click="recheckSetup">复查安装状态</button>
    </section>
  </main>
  <main id="login-view" ref="loginView" class="login-shell" :hidden="view !== 'login'">
    <section class="login-intro" aria-labelledby="login-title">
      <div class="brand-lockup"><span class="brand-mark" aria-hidden="true">GFS</span><span class="brand-name" data-i18n="brand.name">文件中转台</span></div>
      <div class="login-statement"><p class="eyebrow" data-i18n="login.eyebrow">私有文件交换</p><h1 id="login-title"><span data-i18n="login.titleLine1">文件流转</span><br><span data-i18n="login.titleLine2">控制始终在手</span></h1><p data-i18n="login.description">上传任意格式的文件，管理全部资源，并按需创建或撤销分享链接。</p></div>
      <p class="system-note"><span aria-hidden="true"></span> <span data-i18n="login.sessionNote">同源浏览器会话</span></p>
    </section>
    <section class="login-card" aria-labelledby="sign-in-title">
      <div><p class="sequence" data-i18n="login.sequence">01 / 身份验证</p><h2 id="sign-in-title" data-i18n="login.formTitle">进入文件中转台</h2><p class="muted" data-i18n="login.help">使用账户凭据继续。</p></div>
      <form id="login-form" class="stacked-form" @submit.prevent="submitLogin">
        <label for="username" data-i18n="common.username">用户名</label><input id="username" ref="username" name="username" type="text" autocomplete="username" autocapitalize="none" spellcheck="false" required>
        <label for="password" data-i18n="common.password">密码</label><input id="password" ref="password" name="password" type="password" autocomplete="current-password" required>
        <button id="login-button" ref="loginButton" class="button button-primary button-wide" type="submit" :disabled="loginBusy" data-i18n="login.button">登录</button>
      </form>
      <p id="login-status" class="status-line" role="status" aria-live="polite" data-i18n-runtime="login.checking" data-i18n-values="{}">正在检查会话...</p>
      <a class="login-back" href="/" data-i18n="nav.public">返回公开资源</a>
    </section>
  </main>
</template>
