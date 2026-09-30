window.addEventListener("gfs:auth-ready", function () {
  "use strict";

  const csrfCookieName = location.protocol === "http:" ? "gfs_insecure_http_csrf" : "__Host-gfs_csrf";
  const enableHTTPConfirmation = "ENABLE_CLEARTEXT_HTTP_EXPOSURE_V1";
  const disableHTTPConfirmation = "DISABLE_HTTP_AND_CONTINUE_VIA_HTTPS_V1";
  const translations = {
    "zh-CN": {
      "page.title": "GFS 文件中转台",
      "setup.recheck": "复查安装状态",
      "setup.uncertain": "初始化结果不确定，请勿重复提交。请只读复查安装状态；仍无法确认时联系运维人员。",
      "language.label": "界面语言",
      "skip.files": "跳到文件列表",
      "warning.http": "当前使用不安全的 HTTP。同一网络中的观察者可能读取登录凭据和文件。",
      "brand.label": "GFS 文件中转台",
      "brand.homeLabel": "GFS 文件中转台首页",
      "brand.name": "文件中转台",
      "common.username": "用户名",
      "common.password": "密码",
      "common.refresh": "刷新",
      "common.close": "关闭",
      "common.unknown": "未知",
      "setup.loading": "正在检查安装状态...",
      "setup.eyebrow": "一次性初始化",
      "setup.titleLine1": "创建首个",
      "setup.titleLine2": "管理空间",
      "setup.description": "创建初始管理员账户。数据库、监听器、TLS、代理和密钥设置仍由运维人员控制。",
      "setup.progressLabel": "初始化进度",
      "setup.progressAdmin": "管理员",
      "setup.progressLogin": "登录",
      "setup.sequence": "01 / 管理员",
      "setup.formTitle": "初始化访问权限",
      "setup.help": "使用运行中进程直接提供的一次性初始化令牌。",
      "setup.username": "管理员用户名",
      "setup.confirmPassword": "确认密码",
      "setup.token": "初始化令牌",
      "setup.tokenHint": "43 个字符，使用规范的无填充 base64url 格式。",
      "setup.createButton": "创建管理员",
      "setup.creatingButton": "正在创建管理员...",
      "setup.enterDetails": "请输入管理员信息和一次性初始化令牌。",
      "setup.passwordMismatch": "两次输入的密码不一致。",
      "setup.invalidToken": "初始化令牌必须是 43 个字符的无填充 base64url。",
      "setup.initializing": "正在初始化管理员访问权限...",
      "setup.complete": "初始化完成，请使用管理员账户登录。",
      "setup.alreadyComplete": "初始化已经完成，请登录。",
      "setup.unavailable": "网页初始化不可用，请联系运维人员启用一次性初始化令牌。",
      "login.eyebrow": "私有文件交换",
      "login.titleLine1": "文件流转",
      "login.titleLine2": "控制始终在手",
      "login.description": "上传任意格式的文件，管理全部资源，并按需创建或撤销分享链接。",
      "login.sessionNote": "同源浏览器会话",
      "login.sequence": "01 / 身份验证",
      "login.formTitle": "进入文件中转台",
      "login.help": "使用账户凭据继续。",
      "login.button": "登录",
      "login.signingInButton": "正在登录...",
      "login.checking": "正在检查会话...",
      "login.continue": "请登录以继续。",
      "login.starting": "正在启动安全登录...",
      "login.sessionEnded": "会话已结束，请重新登录。",
      "login.statusUnavailable": "无法验证安装或会话状态。",
      "account.signedIn": "已登录",
      "account.fallback": "账户",
      "account.logout": "退出登录",
      "workspace.eyebrow": "文件管理空间",
      "workspace.title": "你的文件台账",
      "workspace.description": "原始文件私有保存在你的账户下。分享访问相互独立、可设置期限，并可随时撤销。",
      "upload.sequence": "新建资源",
      "upload.title": "上传文件",
      "upload.description": "支持任意文件类型，每次上传一个文件。",
      "upload.choose": "选择文件或拖放到这里",
      "upload.noneSelected": "尚未选择文件",
      "upload.button": "上传文件",
      "upload.uploadingButton": "正在上传...",
      "upload.chooseFirst": "请先选择要上传的文件。",
      "upload.uploading": "正在上传 {name}...",
      "upload.ready": "文件已就绪，可以上传。",
      "upload.complete": "上传完成。",
      "upload.completeWithID": "上传完成，已创建资源 {id}。",
      "resources.sequence": "02 / 资源索引",
      "resources.title": "你管理的文件",
      "resources.listLabel": "你的资源",
      "resources.loadMore": "加载更早的文件",
      "resources.empty": "暂无文件。上传的第一个文件将显示在这里。",
      "resources.untitled": "未命名文件",
      "resources.unknownType": "未知类型",
      "resources.dateUnavailable": "日期不可用",
      "resources.sizeUnavailable": "大小不可用",
      "resources.download": "下载",
      "resources.shares": "分享",
      "resources.delete": "删除",
      "resources.refreshing": "正在刷新文件...",
      "resources.loadingOlder": "正在加载更早的文件...",
      "resources.count": "共 {count} 个资源",
      "resources.countOne": "共 {count} 个资源",
      "resources.countOther": "共 {count} 个资源",
      "resources.deleteConfirm": "确定要将“{name}”移入回收站吗？关联的公开发布和直接分享将立即撤销。",
      "resources.deleting": "正在将 {name} 移入回收站...",
      "resources.deleted": "资源已移入回收站。",
      "resources.recycleChecked": "已复查服务端状态；资源仍为有效状态，可按需要重新操作。",
      "resources.recycleUnknown": "无法确认回收结果，请勿重试；请稍后刷新核对。",
      "listener.sequence": "04 / 网络暴露",
      "listener.title": "明文 HTTP 监听器",
      "listener.unavailable": "不可用",
      "listener.desired": "期望状态",
      "listener.effective": "当前状态",
      "listener.stateVersion": "状态版本",
      "listener.lastChanged": "上次变更",
      "listener.loadingRisk": "正在加载监听器控制状态...",
      "listener.currentPassword": "当前管理员密码",
      "listener.confirmation": "请完整输入风险确认短语",
      "listener.changeButton": "更改 HTTP 暴露状态",
      "listener.enabled": "已启用",
      "listener.disabled": "已禁用",
      "listener.exposed": "HTTP 已暴露",
      "listener.closed": "HTTP 已关闭",
      "listener.invalidResponse": "监听器控制响应无效。",
      "listener.divergedRisk": "持久状态与运行时状态不一致。请重启应用完成同步后再更改暴露状态。",
      "listener.restartRequired": "监听器状态需要重启应用。",
      "listener.enableButton": "启用明文 HTTP",
      "listener.disableButton": "禁用 HTTP 监听器",
      "listener.enableRisk": "启用 HTTP 会向网络观察者暴露凭据、会话和文件。此控制无法更改已配置的地址或端口。",
      "listener.disableRisk": "禁用 HTTP 将排空明文监听器。请通过当前 HTTPS 页面继续管理。",
      "listener.checking": "正在检查 HTTP 暴露状态...",
      "listener.httpsOnly": "监听器控制仅可通过 HTTPS 使用。",
      "listener.refreshRequired": "请刷新或重启后再更改 HTTP 暴露状态。",
      "listener.confirmationMismatch": "请完整输入页面显示的风险确认短语。",
      "listener.passwordRequired": "请输入当前管理员密码。",
      "listener.preparing": "正在准备明文 HTTP 暴露...",
      "listener.draining": "正在排空 HTTP 监听器...",
      "listener.enabledSuccess": "明文 HTTP 已启用。",
      "listener.disabledSuccess": "HTTP 已禁用，请继续通过 HTTPS 管理。",
      "error.csrfMissing": "CSRF Cookie 缺失，请刷新页面后重新登录。",
      "error.clipboardDenied": "剪贴板访问被拒绝。",
      "error.requestFailed": "请求失败（状态码 {status}）。",
      "error.generic": "无法完成请求。",
      "error.service_unavailable": "服务暂时不可用，请稍后重试。",
      "error.invalid_request": "请求无效，请检查输入。",
      "error.misdirected_request": "当前地址不由此服务提供。",
      "error.internal_error": "无法完成请求，请稍后重试。",
      "error.https_required": "此操作需要使用 HTTPS。",
      "error.not_found": "未找到资源。",
      "error.method_not_allowed": "不允许使用此请求方法。",
      "error.unsupported_media_type": "不支持此内容类型。",
      "error.login_failed": "登录失败，请检查用户名和密码。",
      "error.too_many_requests": "请求过于频繁，请稍后重试。",
      "error.origin_rejected": "浏览器请求被拒绝，请刷新页面后重试。",
      "error.csrf_rejected": "浏览器请求被拒绝，请刷新页面后重试。",
      "error.reauthentication_failed": "重新验证失败，请检查当前密码。",
      "error.authentication_failed": "身份验证失败，请重新登录。",
      "error.permission_denied": "没有执行此操作的权限。",
      "error.bootstrap_denied": "初始化请求被拒绝。",
      "error.conflict": "请求与当前状态冲突，请刷新后重试。",
      "error.length_required": "请求必须包含内容长度。",
      "error.payload_too_large": "上传内容过大。",
      "error.insufficient_storage": "存储空间不足。",
      "error.commit_unknown": "上传结果不确定，请勿重复上传。请刷新文件列表并核对是否已创建资源。",
      "error.commit_unknownWithID": "上传结果不确定，请勿重复上传。请刷新文件列表并核对资源 {id}。"
    },
    "en": {
      "page.title": "GFS Transfer Desk",
      "setup.recheck": "Check installation status",
      "setup.uncertain": "Initialization outcome is uncertain. Do not submit again. Check installation status; contact your operator if it remains unconfirmed.",
      "language.label": "Interface language",
      "skip.files": "Skip to files",
      "warning.http": "Insecure HTTP is enabled. Network observers can read credentials and files.",
      "brand.label": "GFS Transfer Desk",
      "brand.homeLabel": "GFS Transfer Desk home",
      "brand.name": "Transfer Desk",
      "common.username": "Username",
      "common.password": "Password",
      "common.refresh": "Refresh",
      "common.close": "Close",
      "common.unknown": "Unknown",
      "setup.loading": "Checking installation status...",
      "setup.eyebrow": "One-time setup",
      "setup.titleLine1": "Claim the",
      "setup.titleLine2": "first desk.",
      "setup.description": "Create the initial administrator account. Database, listener, TLS, proxy, and key settings remain under operator control.",
      "setup.progressLabel": "Setup progress",
      "setup.progressAdmin": "Administrator",
      "setup.progressLogin": "Sign in",
      "setup.sequence": "01 / ADMINISTRATOR",
      "setup.formTitle": "Initialize access",
      "setup.help": "Use the one-time setup token provided directly by the running process.",
      "setup.username": "Administrator username",
      "setup.confirmPassword": "Confirm password",
      "setup.token": "Setup token",
      "setup.tokenHint": "Canonical unpadded base64url, 43 characters.",
      "setup.createButton": "Create administrator",
      "setup.creatingButton": "Creating administrator...",
      "setup.enterDetails": "Enter the administrator details and one-time setup token.",
      "setup.passwordMismatch": "Passwords do not match.",
      "setup.invalidToken": "The setup token must be 43 unpadded base64url characters.",
      "setup.initializing": "Initializing administrator access...",
      "setup.complete": "Setup complete. Sign in with the administrator account.",
      "setup.alreadyComplete": "Setup is already complete. Sign in to continue.",
      "setup.unavailable": "Web setup is unavailable. Ask the operator to enable the one-time setup token.",
      "login.eyebrow": "Private file exchange",
      "login.titleLine1": "Files move.",
      "login.titleLine2": "Control stays.",
      "login.description": "Upload without format restrictions, manage every resource, and issue links that can be revoked on your terms.",
      "login.sessionNote": "Same-origin browser session",
      "login.sequence": "01 / AUTHENTICATE",
      "login.formTitle": "Open your desk",
      "login.help": "Use your account credentials to continue.",
      "login.button": "Sign in",
      "login.signingInButton": "Signing in...",
      "login.checking": "Checking session...",
      "login.continue": "Sign in to continue.",
      "login.starting": "Starting secure sign-in...",
      "login.sessionEnded": "Your session ended. Sign in again.",
      "login.statusUnavailable": "Installation or session status could not be verified.",
      "account.signedIn": "SIGNED IN",
      "account.fallback": "Account",
      "account.logout": "Log out",
      "workspace.eyebrow": "Owner workspace",
      "workspace.title": "Your transfer ledger",
      "workspace.description": "Private originals stay under your account. Share access is separate, temporary, and revocable.",
      "upload.sequence": "NEW RESOURCE",
      "upload.title": "Put a file on the desk",
      "upload.description": "Any file type. One file per intake.",
      "upload.choose": "Choose or drop a file",
      "upload.noneSelected": "No file selected",
      "upload.button": "Upload file",
      "upload.uploadingButton": "Uploading...",
      "upload.chooseFirst": "Choose a file before uploading.",
      "upload.uploading": "Uploading {name}...",
      "upload.ready": "Ready to upload.",
      "upload.complete": "Upload complete.",
      "upload.completeWithID": "Upload complete. Resource {id} created.",
      "resources.sequence": "02 / RESOURCE INDEX",
      "resources.title": "Files under your control",
      "resources.listLabel": "Your resources",
      "resources.loadMore": "Load older files",
      "resources.empty": "No files yet. Your first upload will appear here.",
      "resources.untitled": "Untitled file",
      "resources.unknownType": "Unknown type",
      "resources.dateUnavailable": "Date unavailable",
      "resources.sizeUnavailable": "Size unavailable",
      "resources.download": "Download",
      "resources.shares": "Shares",
      "resources.delete": "Delete",
      "resources.refreshing": "Refreshing files...",
      "resources.loadingOlder": "Loading older files...",
      "resources.count": "{count} resources",
      "resources.countOne": "{count} resource",
      "resources.countOther": "{count} resources",
      "resources.deleteConfirm": "Move “{name}” to the recycle bin? Its Publication and direct Shares will be revoked immediately.",
      "resources.deleting": "Moving {name} to the recycle bin...",
      "resources.deleted": "Resource moved to the recycle bin.",
      "resources.recycleChecked": "Server state was checked; the resource remains active and may be retried if intended.",
      "resources.recycleUnknown": "The recycle outcome could not be confirmed. Do not retry; refresh and reconcile later.",
      "listener.sequence": "04 / NETWORK EXPOSURE",
      "listener.title": "Cleartext HTTP listener",
      "listener.unavailable": "Unavailable",
      "listener.desired": "Desired",
      "listener.effective": "Effective",
      "listener.stateVersion": "State version",
      "listener.lastChanged": "Last changed",
      "listener.loadingRisk": "Loading listener control state...",
      "listener.currentPassword": "Current administrator password",
      "listener.confirmation": "Type the risk confirmation exactly",
      "listener.changeButton": "Change HTTP exposure",
      "listener.enabled": "enabled",
      "listener.disabled": "disabled",
      "listener.exposed": "HTTP exposed",
      "listener.closed": "HTTP closed",
      "listener.invalidResponse": "The listener control response was invalid.",
      "listener.divergedRisk": "Durable and runtime states differ. Restart the application to reconcile before changing exposure again.",
      "listener.restartRequired": "Listener state requires an application restart.",
      "listener.enableButton": "Enable cleartext HTTP",
      "listener.disableButton": "Disable HTTP listener",
      "listener.enableRisk": "Enabling HTTP exposes credentials, sessions, and files to network observers. This control cannot change the configured address or port.",
      "listener.disableRisk": "Disabling HTTP drains the cleartext listener. Continue administration through this HTTPS page.",
      "listener.checking": "Checking HTTP exposure...",
      "listener.httpsOnly": "Listener control is available only through HTTPS.",
      "listener.refreshRequired": "Refresh or restart before changing HTTP exposure.",
      "listener.confirmationMismatch": "Type the complete risk confirmation exactly as shown.",
      "listener.passwordRequired": "Enter your current administrator password.",
      "listener.preparing": "Preparing cleartext HTTP exposure...",
      "listener.draining": "Draining the HTTP listener...",
      "listener.enabledSuccess": "Cleartext HTTP is enabled.",
      "listener.disabledSuccess": "HTTP is disabled. Continue through HTTPS.",
      "error.csrfMissing": "The CSRF cookie is missing. Refresh the page and sign in again.",
      "error.clipboardDenied": "Clipboard access was denied.",
      "error.requestFailed": "Request failed ({status}).",
      "error.generic": "The request could not be completed.",
      "error.service_unavailable": "Service is temporarily unavailable. Try again later.",
      "error.invalid_request": "The request is not valid. Check your input.",
      "error.misdirected_request": "The request host is not served here.",
      "error.internal_error": "The request could not be completed. Try again later.",
      "error.https_required": "HTTPS is required for this operation.",
      "error.not_found": "The resource was not found.",
      "error.method_not_allowed": "The request method is not allowed.",
      "error.unsupported_media_type": "The content type is not supported.",
      "error.login_failed": "Login failed. Check your username and password.",
      "error.too_many_requests": "Too many requests. Try again later.",
      "error.origin_rejected": "The browser request was rejected. Refresh and try again.",
      "error.csrf_rejected": "The browser request was rejected. Refresh and try again.",
      "error.reauthentication_failed": "Reauthentication failed. Check your current password.",
      "error.authentication_failed": "Authentication failed. Sign in again.",
      "error.permission_denied": "Permission was denied.",
      "error.bootstrap_denied": "Bootstrap was denied.",
      "error.conflict": "The request conflicts with current state. Refresh and try again.",
      "error.length_required": "Content length is required.",
      "error.payload_too_large": "The request payload is too large.",
      "error.insufficient_storage": "Storage capacity is insufficient.",
      "error.commit_unknown": "The upload outcome is uncertain. Do not upload it again. Refresh the file list and reconcile the result.",
      "error.commit_unknownWithID": "The upload outcome is uncertain. Do not upload it again. Refresh the file list and reconcile resource {id}."
    }
  };
  let locale = "zh-CN";

  const elements = {
    setupLoading: document.getElementById("setup-loading"),
    setupView: document.getElementById("setup-view"),
    setupForm: document.getElementById("setup-form"),
    setupButton: document.getElementById("setup-button"),
    setupRecheck: document.getElementById("setup-recheck"),
    setupStatus: document.getElementById("setup-status"),
    setupUsername: document.getElementById("setup-username"),
    setupPassword: document.getElementById("setup-password"),
    setupPasswordConfirm: document.getElementById("setup-password-confirm"),
    setupToken: document.getElementById("setup-token"),
    loginView: document.getElementById("login-view"),
    loginForm: document.getElementById("login-form"),
    loginButton: document.getElementById("login-button"),
    loginStatus: document.getElementById("login-status"),
    username: document.getElementById("username"),
    password: document.getElementById("password"),
    appView: document.getElementById("app-view"),
    accountName: document.getElementById("account-name"),
    logoutButton: document.getElementById("logout-button"),
    workspaceStatus: document.getElementById("workspace-status"),
    skipLink: document.querySelector(".skip-link"),
    insecureTransportWarning: document.getElementById("insecure-transport-warning"),
    httpListenerPanel: document.getElementById("http-listener-panel"),
    httpListenerBadge: document.getElementById("http-listener-badge"),
    httpListenerDesired: document.getElementById("http-listener-desired"),
    httpListenerEffective: document.getElementById("http-listener-effective"),
    httpListenerVersion: document.getElementById("http-listener-version"),
    httpListenerUpdated: document.getElementById("http-listener-updated"),
    httpListenerForm: document.getElementById("http-listener-form"),
    httpListenerRisk: document.getElementById("http-listener-risk"),
    httpListenerPassword: document.getElementById("http-listener-password"),
    httpListenerPhrase: document.getElementById("http-listener-phrase"),
    httpListenerConfirmation: document.getElementById("http-listener-confirmation"),
    httpListenerButton: document.getElementById("http-listener-button"),
    httpListenerStatus: document.getElementById("http-listener-status"),
    languageSwitchers: document.querySelectorAll("[data-language-switcher]")
  };

  const state = {
    authenticated: false,
    accountRole: "",
    httpListener: null,
    loggingOut: false,
    tokenBusy: false,
    uploadBusy: false,
    recycleBusy: false,
    libraryBusy: false,
    resourceBusy: false,
    adminBusy: false,
    sessionEpoch: 0
  };

  function translate(key, values) {
    const table = translations[locale];
    const fallback = translations.en;
    let message = table[key] === undefined ? fallback[key] : table[key];
    if (message === undefined) {
      return key;
    }
    for (const name of Object.keys(values || {})) {
      message = message.replaceAll("{" + name + "}", function () { return String(values[name]); });
    }
    return message;
  }

  function setTranslatedText(node, key, values) {
    node.dataset.i18nRuntime = key;
    node.dataset.i18nValues = JSON.stringify(values || {});
    node.textContent = translate(key, values);
  }

  function setTranslatedStatus(node, key, values, tone) {
    setTranslatedText(node, key, values);
    setStatus(node, translate(key, values), tone, true);
  }

  function applyLocale(nextLocale) {
    locale = translations[nextLocale] ? nextLocale : "zh-CN";
    document.documentElement.lang = locale;
    document.title = translate("page.title");
    for (const node of document.querySelectorAll("[data-i18n]")) {
      node.textContent = translate(node.dataset.i18n);
    }
    for (const node of document.querySelectorAll("[data-i18n-aria-label]")) {
      node.setAttribute("aria-label", translate(node.dataset.i18nAriaLabel));
    }
    for (const switcher of elements.languageSwitchers) {
      for (const button of switcher.querySelectorAll("[data-locale]")) {
        button.setAttribute("aria-pressed", String(button.dataset.locale === locale));
      }
    }
    for (const node of document.querySelectorAll("[data-i18n-runtime]")) {
      let values = {};
      try {
        values = JSON.parse(node.dataset.i18nValues || "{}");
      } catch (_error) {
        values = {};
      }
      node.textContent = translate(node.dataset.i18nRuntime, values);
    }
    if (state.httpListener) {
      localizeHTTPListenerControl(state.httpListener);
    }
    if (elements.setupButton.disabled && !setupUncertain) {
      elements.setupButton.textContent = translate("setup.creatingButton");
    }
    if (elements.loginButton.disabled) {
      elements.loginButton.textContent = translate("login.signingInButton");
    }
    window.dispatchEvent(new CustomEvent("gfs:locale", { detail: { locale: locale } }));
  }

  if (location.protocol === "http:") {
    elements.insecureTransportWarning.hidden = false;
  }

  class APIError extends Error {
    constructor(status, code, message, payload) {
      super(message);
      this.name = "APIError";
      this.status = status;
      this.code = code;
      this.payload = payload;
    }
  }

  class LocalizedError extends Error {
    constructor(key, values) {
      super(translate(key, values));
      this.name = "LocalizedError";
      this.key = key;
      this.values = values || {};
    }
  }

  function responseErrorCode(payload) {
    if (payload && payload.error && typeof payload.error.code === "string") {
      return payload.error.code;
    }
    if (payload && typeof payload.code === "string") {
      return payload.code;
    }
    return "";
  }

  function validErrorPayload(payload, status, contract) {
    if (!payload || typeof payload !== "object" || Array.isArray(payload)) return false;
    const keys = Object.keys(payload).sort();
    if (keys.join("\n") !== "error" && keys.join("\n") !== "error\nresource_id") return false;
    const detail = payload.error;
    if (!detail || typeof detail !== "object" || Array.isArray(detail) || Object.keys(detail).sort().join("\n") !== "code\nmessage\nrequest_id" ||
        typeof detail.code !== "string" || !detail.code || typeof detail.message !== "string" || !detail.message || typeof detail.request_id !== "string" || !detail.request_id) return false;
    if (!contract || !contract[status] || !contract[status].includes(detail.code)) return false;
    if (payload.resource_id !== undefined) return contract.allowResourceID === true && status === 500 && detail.code === "commit_unknown" && Number.isSafeInteger(payload.resource_id) && payload.resource_id > 0;
    return true;
  }

  const collectionErrors = Object.freeze({ 400: ["invalid_request"], 401: ["unauthenticated"], 403: ["permission_denied"], 429: ["rate_limited"], 500: ["internal_error"], 503: ["service_unavailable"] });
  const readErrors = Object.freeze(Object.assign({}, collectionErrors, { 404: ["not_found"] }));
  const createErrors = Object.freeze(Object.assign({}, readErrors, { 409: ["conflict"] }));
  const adminReadErrors = Object.freeze({ 400: ["invalid_request"], 401: ["unauthenticated"], 403: ["permission_denied"], 404: ["not_found"], 429: ["rate_limited"], 500: ["internal_error"], 503: ["service_unavailable"] });
  const adminMutationErrors = Object.freeze(Object.assign({}, adminReadErrors, { 409: ["conflict"] }));
  const tagCreateErrors = Object.freeze({ 400: ["invalid_request"], 401: ["unauthenticated"], 403: ["permission_denied"], 409: ["conflict"], 429: ["rate_limited"], 500: ["internal_error"], 503: ["service_unavailable"] });
  const tagDeleteErrors = Object.freeze({ 400: ["invalid_request"], 401: ["unauthenticated"], 403: ["permission_denied"], 404: ["not_found"], 429: ["rate_limited"], 500: ["internal_error"], 503: ["service_unavailable"] });
  const uploadErrors = Object.freeze({ 400: ["invalid_request"], 401: ["unauthenticated"], 403: ["permission_denied", "quota_exceeded"], 404: ["not_found"], 413: ["invalid_request"], 429: ["rate_limited"], 500: ["internal_error", "commit_unknown"], 503: ["service_unavailable"], 507: ["insufficient_storage"], allowResourceID: true });

  function setStatus(node, message, tone, translated) {
    node.textContent = message || "";
    if (!translated) {
      delete node.dataset.i18nRuntime;
      delete node.dataset.i18nValues;
    }
    if (tone) {
      node.dataset.tone = tone;
    } else {
      delete node.dataset.tone;
    }
  }

  function cookieValue(name) {
    const cookies = document.cookie ? document.cookie.split(";") : [];
    for (const cookie of cookies) {
      const part = cookie.trim();
      const separator = part.indexOf("=");
      if (separator < 0 || part.slice(0, separator) !== name) {
        continue;
      }
      const value = part.slice(separator + 1);
      try {
        return decodeURIComponent(value);
      } catch (_error) {
        return value;
      }
    }
    return "";
  }

  function responseErrorMessage(payload, status) {
    if (payload && payload.error && typeof payload.error.message === "string") {
      return payload.error.message;
    }
    if (payload && typeof payload.message === "string") {
      return payload.message;
    }
    if (payload && typeof payload.error === "string") {
      return payload.error;
    }
    return "Request failed (" + status + ").";
  }

  async function api(path, options) {
    const input = options || {};
    const method = (input.method || "GET").toUpperCase();
    const headers = new Headers(input.headers || {});
    headers.set("Accept", "application/json");

    if (input.csrf !== false && method !== "GET" && method !== "HEAD" && method !== "OPTIONS") {
      const token = cookieValue(csrfCookieName);
      if (!token) {
        throw new LocalizedError("error.csrfMissing");
      }
      headers.set("X-CSRF-Token", token);
    }

    const requestOptions = {
      method: method,
      headers: headers,
      credentials: "same-origin"
    };
    if (Object.prototype.hasOwnProperty.call(input, "body")) {
      requestOptions.body = input.body;
    }

    const response = await fetch(path, requestOptions);
    let payload = null;
    let responseText = "";
    if (response.status !== 204) {
      responseText = await response.text();
      if (responseText) {
        try {
          payload = JSON.parse(responseText);
        } catch (_error) {
          payload = null;
        }
      }
    }
    const responseMediaType = (response.headers.get("Content-Type") || "").split(";", 1)[0].trim().toLowerCase();
    if (!response.ok && input.errorContract && (responseMediaType !== "application/json" || !validErrorPayload(payload, response.status, input.errorContract))) {
      throw new APIError(response.status, "response_contract_mismatch", "response did not match the API contract", payload);
    }
    if (!response.ok) {
      throw new APIError(response.status, responseErrorCode(payload), responseErrorMessage(payload, response.status), payload);
    }
    if (input.expectedStatus !== undefined && response.status !== input.expectedStatus || input.emptyResponse === true && responseText !== "" ||
        input.jsonResponse === true && (!responseText || responseMediaType !== "application/json" || payload === null)) {
      throw new APIError(response.status, "response_contract_mismatch", "response did not match the API contract", payload);
    }
    return payload;
  }

  async function authenticatedAPIRequest(path, options) {
    if (state.loggingOut) {
      throw new Error("session is ending");
    }
    const sessionEpoch = state.sessionEpoch;
    try {
      const result = await api(path, options);
      if (!state.authenticated || state.loggingOut || sessionEpoch !== state.sessionEpoch) throw new Error("stale session response");
      return result;
    } catch (error) {
      if (error instanceof APIError && error.status === 401 && state.authenticated && sessionEpoch === state.sessionEpoch) {
        showLogin("", "error", "login.sessionEnded");
      }
      throw error;
    }
  }

  window.gfsTokenAPI = Object.freeze({
    list: function (beforeID) {
      const query = new URLSearchParams({ limit: "20" });
      if (beforeID !== null) {
        if (!Number.isSafeInteger(beforeID) || beforeID <= 0) {
          return Promise.reject(new Error("invalid token cursor"));
        }
        query.set("before_id", String(beforeID));
      }
      return authenticatedAPIRequest("/api/v1/tokens?" + query.toString());
    },
    create: function (input) {
      return authenticatedAPIRequest("/api/v1/tokens", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(input)
      });
    },
    revoke: function (tokenID) {
      if (!Number.isSafeInteger(tokenID) || tokenID <= 0) {
        return Promise.reject(new Error("invalid token ID"));
      }
      return authenticatedAPIRequest("/api/v1/tokens/" + tokenID, { method: "DELETE" });
    }
  });
  function adminID(value) {
    return Number.isSafeInteger(value) && value > 0;
  }
  function adminCursor(value) {
    return value === null || adminID(value);
  }
  function adminPageQuery(beforeID) {
    if (!adminCursor(beforeID)) return "?limit=20";
    const query = new URLSearchParams({ limit: "20" });
    if (beforeID !== null) query.set("before_id", String(beforeID));
    return "?" + query.toString();
  }
  function adminJSON(path, options) {
    return authenticatedAPIRequest(path, Object.assign({ expectedStatus: 200, jsonResponse: true, errorContract: adminReadErrors }, options || {}));
  }
  function adminMutation(path, method, body, expectedStatus) {
    if (!state.authenticated || state.accountRole !== "admin") return Promise.reject(new APIError(403, "permission_denied", "administrator access is required", null));
    const options = { method: method, expectedStatus: expectedStatus, jsonResponse: true, errorContract: adminMutationErrors };
    if (body !== undefined) {
      options.headers = { "Content-Type": "application/json" };
      options.body = JSON.stringify(body);
    }
    return authenticatedAPIRequest(path, options);
  }
  const adminCapabilities = ["can_login", "can_upload_web", "can_upload_api", "can_publish_public", "can_create_private_share", "can_share_folder", "can_create_api_token"];
  const adminLimits = ["storage_quota_bytes", "max_file_size_bytes", "max_file_count", "monthly_egress_bytes", "download_bandwidth_bps", "max_share_lifetime_seconds", "max_share_downloads"];
  function adminCapabilitiesValid(value, nullable) {
    return value && typeof value === "object" && !Array.isArray(value) && Object.keys(value).sort().join("\n") === adminCapabilities.slice().sort().join("\n") && adminCapabilities.every(function (key) { return nullable ? value[key] === null || typeof value[key] === "boolean" : typeof value[key] === "boolean"; });
  }
  function adminLimitsValid(value, nullable) {
    return value && typeof value === "object" && !Array.isArray(value) && Object.keys(value).sort().join("\n") === adminLimits.slice().sort().join("\n") && adminLimits.every(function (key) { return nullable ? value[key] === null || Number.isSafeInteger(value[key]) && value[key] >= 0 : Number.isSafeInteger(value[key]) && value[key] >= 0; });
  }
  function validAdminGroup(input, replacement) {
    const keys = replacement ? ["expected_policy_version", "name", "status", "capabilities", "numeric_limits"] : ["name", "status", "capabilities", "numeric_limits"];
    return input && typeof input === "object" && !Array.isArray(input) && Object.keys(input).sort().join("\n") === keys.sort().join("\n") && typeof input.name === "string" && input.name.length > 0 && input.name.length <= 255 && input.name.trim() === input.name && !/\p{Cc}/u.test(input.name) && (input.status === "active" || input.status === "disabled") && (!replacement || adminID(input.expected_policy_version)) && adminCapabilitiesValid(input.capabilities, false) && adminLimitsValid(input.numeric_limits, false);
  }
  function validAdminUser(input) {
    return input && typeof input === "object" && !Array.isArray(input) && Object.keys(input).sort().join("\n") === "group_id\npassword\nusername" && typeof input.username === "string" && input.username.length > 0 && input.username.length <= 191 && input.username.trim() === input.username && !/\p{Cc}/u.test(input.username) && typeof input.password === "string" && input.password.length > 0 && adminID(input.group_id);
  }
  function validAdminOverride(input) {
    return input && typeof input === "object" && !Array.isArray(input) && Object.keys(input).sort().join("\n") === "capabilities\nexpected_policy_version\nnumeric_limits" && adminID(input.expected_policy_version) && adminCapabilitiesValid(input.capabilities, true) && adminLimitsValid(input.numeric_limits, true);
  }
  window.gfsAdminAPI = Object.freeze({
    stats: function () { return adminJSON("/api/v1/admin/stats"); },
    getIndexing: function () { return adminJSON("/api/v1/settings/indexing"); },
    setIndexing: function (enabled, expectedVersion) { return typeof enabled === "boolean" && adminID(expectedVersion) ? adminMutation("/api/v1/settings/indexing", "PUT", { enabled: enabled, expected_version: expectedVersion }, 200) : Promise.reject(new APIError(400, "invalid_request", "invalid indexing request", null)); },
    listAdminResources: function (beforeID) { if (!adminCursor(beforeID)) return Promise.reject(new Error("invalid admin resource cursor")); return adminJSON("/api/v1/admin/resources" + adminPageQuery(beforeID)); },
    getAdminResource: function (resourceID) { return adminID(resourceID) ? adminJSON("/api/v1/admin/resources/" + resourceID) : Promise.reject(new Error("invalid resource ID")); },
    publishResource: function (resourceID) { return adminID(resourceID) ? adminMutation("/api/v1/admin/resources/" + resourceID + "/publication", "POST", undefined, 201) : Promise.reject(new Error("invalid resource ID")); },
    mutatePublication: function (publicationID, action, reason) {
      if (!adminID(publicationID) || !["hide", "unhide", "rotate", "revoke"].includes(action) || action === "revoke" && (typeof reason !== "string" || !reason || [...reason].length > 1024 || reason.trim() !== reason || /\p{Cc}/u.test(reason))) return Promise.reject(new APIError(400, "invalid_request", "invalid publication request", null));
      return adminMutation("/api/v1/admin/publications/" + publicationID + "/" + action, "POST", action === "revoke" ? { reason: reason } : undefined, 200);
    },
    clearPublicationBlock: function (resourceID, publish) { return adminID(resourceID) && typeof publish === "boolean" ? adminMutation("/api/v1/admin/resources/" + resourceID + "/publication-block/clear", "POST", { publish: publish }, 200) : Promise.reject(new APIError(400, "invalid_request", "invalid publication block request", null)); },
    getGroup: function (groupID) { return adminID(groupID) ? adminJSON("/api/v1/groups/" + groupID) : Promise.reject(new APIError(400, "invalid_request", "invalid group ID", null)); },
    listGroups: function (beforeID) {
      if (!adminCursor(beforeID)) return Promise.reject(new Error("invalid group cursor"));
      const query = new URLSearchParams({ limit: "20" });
      if (beforeID !== null) query.set("before_id", String(beforeID));
      return adminJSON("/api/v1/groups?" + query.toString());
    },
    createGroup: function (input) { return validAdminGroup(input, false) ? adminMutation("/api/v1/groups", "POST", input, 201) : Promise.reject(new APIError(400, "invalid_request", "invalid group request", null)); },
    replaceGroup: function (groupID, input) { return adminID(groupID) && validAdminGroup(input, true) ? adminMutation("/api/v1/groups/" + groupID, "PUT", input, 200) : Promise.reject(new APIError(400, "invalid_request", "invalid group request", null)); },
    deleteGroup: function (groupID) { return adminID(groupID) ? adminMutation("/api/v1/groups/" + groupID, "DELETE", undefined, 200) : Promise.reject(new Error("invalid group ID")); },
    listUsers: function (beforeID) {
      if (!adminCursor(beforeID)) return Promise.reject(new Error("invalid user cursor"));
      const query = new URLSearchParams({ limit: "20" });
      if (beforeID !== null) query.set("before_id", String(beforeID));
      return adminJSON("/api/v1/users?" + query.toString());
    },
    createUser: function (input) { return validAdminUser(input) ? adminMutation("/api/v1/users", "POST", input, 201) : Promise.reject(new APIError(400, "invalid_request", "invalid user request", null)); },
    setUserStatus: function (userID, status) { return adminID(userID) && (status === "active" || status === "disabled") ? adminMutation("/api/v1/users/" + userID + "/status", "PUT", { status: status }, 200) : Promise.reject(new Error("invalid user status")); },
    setUserGroup: function (userID, groupID) { return adminID(userID) && adminID(groupID) ? adminMutation("/api/v1/users/" + userID + "/group", "PUT", { group_id: groupID }, 200) : Promise.reject(new Error("invalid user group")); },
    getOverride: function (userID) { return adminID(userID) ? adminJSON("/api/v1/users/" + userID + "/policy-override") : Promise.reject(new Error("invalid user ID")); },
    replaceOverride: function (userID, input) { return adminID(userID) && validAdminOverride(input) ? adminMutation("/api/v1/users/" + userID + "/policy-override", "PUT", input, 200) : Promise.reject(new Error("invalid override request")); },
    clearOverride: function (userID) { return adminID(userID) ? adminMutation("/api/v1/users/" + userID + "/policy-override", "DELETE", undefined, 200) : Promise.reject(new Error("invalid user ID")); }
  });
  function updateLogoutButton() {
    elements.logoutButton.disabled = state.loggingOut || state.tokenBusy || state.uploadBusy || state.recycleBusy || state.libraryBusy || state.resourceBusy || state.adminBusy;
  }
  window.addEventListener("gfs:token-busy", function (event) {
    state.tokenBusy = Boolean(event.detail && event.detail.busy);
    updateLogoutButton();
  });
  window.addEventListener("gfs:upload-busy", function (event) {
    state.uploadBusy = Boolean(event.detail && event.detail.busy);
    updateLogoutButton();
  });
  window.addEventListener("gfs:recycle-busy", function (event) {
    state.recycleBusy = Boolean(event.detail && event.detail.busy);
    updateLogoutButton();
  });
  window.addEventListener("gfs:library-busy", function (event) {
    state.libraryBusy = Boolean(event.detail && event.detail.busy);
    updateLogoutButton();
  });
  window.addEventListener("gfs:admin-busy", function (event) {
    state.adminBusy = Boolean(event.detail && event.detail.busy);
    updateLogoutButton();
  });

  function multipartFile(file) {
    const nameBytes = new TextEncoder().encode(file.name);
    if (!file.name || nameBytes.length > 1024 || file.name.trim() !== file.name || /[\\/\u0000-\u001f\u007f-\u009f]/.test(file.name) || !Number.isSafeInteger(file.size) || file.size < 0) {
      throw new APIError(400, "invalid_request", "file is not valid", null);
    }
    const random = crypto.getRandomValues(new Uint8Array(18));
    const boundary = "----gfs-" + Array.from(random, function (value) { return value.toString(16).padStart(2, "0"); }).join("");
    const token = "[!#$%&'*+.^_`|~0-9A-Za-z-]+";
    const mime = new RegExp("^" + token + "/" + token + "$").test(file.type) ? file.type : "application/octet-stream";
    const filename = file.name.replaceAll("\\", "\\\\").replaceAll('"', '\\"');
    return {
      contentType: "multipart/form-data; boundary=" + boundary,
      body: new Blob([
        "--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" + filename + "\"\r\nContent-Type: " + mime + "\r\n\r\n",
        file,
        "\r\n--" + boundary + "--\r\n"
      ])
    };
  }

  function utf8Header(value) {
    return Array.from(new TextEncoder().encode(value), function (byte) { return String.fromCharCode(byte); }).join("");
  }

  function validUploadMetadata(metadata) {
    return metadata && Number.isSafeInteger(metadata.folderID) && metadata.folderID > 0 && typeof metadata.title === "string" && [...metadata.title].length <= 255 && !/\p{Cc}/u.test(metadata.title) &&
      typeof metadata.description === "string" && [...metadata.description].length <= 4096 && !/\p{Cc}/u.test(metadata.description) && Array.isArray(metadata.tagIDs) && metadata.tagIDs.length <= 100 &&
      metadata.tagIDs.every(function (id, index) { return Number.isSafeInteger(id) && id > 0 && (index === 0 || id > metadata.tagIDs[index - 1]); });
  }

  window.gfsUploadAPI = Object.freeze({
    upload: function (file, metadata, onProgress, kind) {
      if (state.loggingOut || !state.authenticated) {
        throw new Error("session is ending");
      }
      if (!(file instanceof File) || !validUploadMetadata(metadata) || typeof onProgress !== "function" || kind !== undefined && kind !== "text") {
        throw new Error("invalid upload request");
      }
      const csrf = cookieValue(csrfCookieName);
      if (!csrf) {
        throw new LocalizedError("error.csrfMissing");
      }
      const multipart = multipartFile(file);
      const request = new XMLHttpRequest();
      const sessionEpoch = state.sessionEpoch;
      const promise = new Promise(function (resolve, reject) {
        request.open("POST", kind === "text" ? "/api/v1/uploads/text" : "/api/v1/uploads/files");
        request.withCredentials = true;
        request.setRequestHeader("Accept", "application/json");
        request.setRequestHeader("Content-Type", multipart.contentType);
        request.setRequestHeader("X-CSRF-Token", csrf);
        request.setRequestHeader("X-File-Size", String(file.size));
        request.setRequestHeader("X-Folder-ID", String(metadata.folderID));
        request.setRequestHeader("X-Resource-Title", utf8Header(metadata.title));
        request.setRequestHeader("X-Resource-Description", utf8Header(metadata.description));
        if (metadata.tagIDs.length) request.setRequestHeader("X-Tag-IDs", metadata.tagIDs.join(","));
        request.upload.addEventListener("progress", function (event) {
          onProgress(event.loaded, event.total, event.lengthComputable);
        });
        request.addEventListener("load", function () {
          if (!state.authenticated || state.loggingOut || sessionEpoch !== state.sessionEpoch) {
            reject(new Error("stale upload response"));
            return;
          }
          let payload = null;
          if (request.responseText) {
            try {
              payload = JSON.parse(request.responseText);
            } catch (_error) {
              payload = null;
            }
          }
          const mediaType = (request.getResponseHeader("Content-Type") || "").split(";", 1)[0].trim().toLowerCase();
          if (request.status === 201 && request.responseText && mediaType === "application/json" && payload !== null) {
            resolve(payload);
            return;
          }
          if (request.status >= 200 && request.status < 300) {
            reject(new APIError(request.status, "response_contract_mismatch", "response did not match the API contract", payload));
            return;
          }
          if (mediaType !== "application/json" || !validErrorPayload(payload, request.status, uploadErrors)) {
            reject(new APIError(request.status, "response_contract_mismatch", "response did not match the API contract", payload));
            return;
          }
          const error = new APIError(request.status, responseErrorCode(payload), responseErrorMessage(payload, request.status), payload);
          if (request.status === 401 && state.authenticated && sessionEpoch === state.sessionEpoch) {
            showLogin("", "error", "login.sessionEnded");
          }
          reject(error);
        });
        request.addEventListener("error", function () { reject(new Error("upload transport failed")); });
        request.addEventListener("abort", function () { reject(new DOMException("Upload aborted", "AbortError")); });
        request.send(multipart.body);
      });
      return Object.freeze({ promise: promise, abort: function () { request.abort(); } });
    },
    uploadImage: function (file, metadata, publish, onProgress) {
      if (state.loggingOut || !state.authenticated || !(file instanceof File) || !validUploadMetadata(metadata) || typeof publish !== "boolean" || typeof onProgress !== "function") throw new Error("invalid image upload request");
      const csrf = cookieValue(csrfCookieName);
      if (!csrf) throw new LocalizedError("error.csrfMissing");
      const multipart = multipartFile(file), request = new XMLHttpRequest(), sessionEpoch = state.sessionEpoch;
      const promise = new Promise(function (resolve, reject) {
        request.open("POST", "/api/v1/uploads/images/session" + (publish ? "?publish=true" : "")); request.withCredentials = true;
        request.setRequestHeader("Accept", "application/json"); request.setRequestHeader("Content-Type", multipart.contentType); request.setRequestHeader("X-CSRF-Token", csrf);
        request.setRequestHeader("X-File-Size", String(file.size)); request.setRequestHeader("X-Folder-ID", String(metadata.folderID)); request.setRequestHeader("X-Resource-Title", utf8Header(metadata.title)); request.setRequestHeader("X-Resource-Description", utf8Header(metadata.description));
        if (metadata.tagIDs.length) request.setRequestHeader("X-Tag-IDs", metadata.tagIDs.join(","));
        request.upload.addEventListener("progress", function (event) { onProgress(event.loaded, event.total, event.lengthComputable); });
        request.addEventListener("load", function () {
          if (!state.authenticated || state.loggingOut || sessionEpoch !== state.sessionEpoch) { reject(new Error("stale image upload response")); return; }
          let payload = null; if (request.responseText) try { payload = JSON.parse(request.responseText); } catch (_error) { payload = null; }
          const mediaType = (request.getResponseHeader("Content-Type") || "").split(";", 1)[0].trim().toLowerCase();
          if (request.status === 201 && mediaType === "application/json" && payload !== null) { resolve(payload); return; }
          if (mediaType !== "application/json" || !validErrorPayload(payload, request.status, uploadErrors)) { reject(new APIError(request.status, "response_contract_mismatch", "response did not match the API contract", payload)); return; }
          reject(new APIError(request.status, responseErrorCode(payload), responseErrorMessage(payload, request.status), payload));
        });
        request.addEventListener("error", function () { reject(new Error("image upload transport failed")); }); request.addEventListener("abort", function () { reject(new DOMException("Upload aborted", "AbortError")); }); request.send(multipart.body);
      });
      return Object.freeze({ promise: promise, abort: function () { request.abort(); } });
    },
    refreshResources: async function () {
      if (state.loggingOut || !state.authenticated) {
        throw new Error("session is ending");
      }
      if (state.resourceBusy) {
        await new Promise(function (resolve) { window.addEventListener("gfs:resource-idle", resolve, { once: true }); });
      }
      if (state.loggingOut || !state.authenticated) throw new Error("session is ending");
      return new Promise(function (resolve, reject) {
        window.dispatchEvent(new CustomEvent("gfs:library-refresh", { detail: { resolve: resolve, reject: reject } }));
      });
    },
    recheck: function (resourceID) {
      if (!Number.isSafeInteger(resourceID) || resourceID <= 0 || state.loggingOut || !state.authenticated) {
        return Promise.reject(new Error("invalid reconciliation request"));
      }
      return authenticatedAPIRequest("/api/v1/resources/" + resourceID, { expectedStatus: 200, jsonResponse: true, errorContract: readErrors });
    }
  });

  function validID(value) {
    return Number.isSafeInteger(value) && value > 0;
  }

  function validLibraryQuery(query) {
    if (typeof query !== "string" || !query) return false;
    const values = new URLSearchParams(query);
    const names = [...values.keys()];
    const folderID = Number(values.get("folder_id"));
    const tag = values.get("tag_id");
    const type = values.get("type");
    const cursor = values.get("cursor");
    const queryValue = values.get("q");
    const from = values.get("created_from"), to = values.get("created_to"), publication = values.get("publication");
    function validDate(value) {
      if (value === null) return true;
      if (!/^\d{4}-\d{2}-\d{2}$/.test(value) || value < "1970-01-01" || value >= "9999-01-01") return false;
      const date = new Date(value + "T00:00:00Z");
      return !Number.isNaN(date.getTime()) && date.toISOString().slice(0, 10) === value;
    }
    if (new Set(names).size !== names.length || names.some(function (name) { return !["state", "limit", "folder_id", "q", "tag_id", "type", "cursor", "created_from", "created_to", "publication"].includes(name); }) ||
        values.get("state") !== "active" || values.get("limit") !== "20" || !validID(folderID) || tag !== null && !validID(Number(tag)) ||
        type !== null && type !== "file" && type !== "text" && type !== "image" || cursor !== null && (!cursor || cursor.length > 4096) ||
        !validDate(from) || !validDate(to) || from !== null && to !== null && from > to || publication !== null && publication !== "public" && publication !== "private" ||
        queryValue !== null && (!queryValue || queryValue.trim() !== queryValue || [...queryValue].length > 255 || /\p{Cc}/u.test(queryValue))) return false;
    return values.toString().replaceAll("+", "%20") === query;
  }

  function libraryJSON(path, options) {
    return authenticatedAPIRequest(path, Object.assign({ expectedStatus: 200, jsonResponse: true, errorContract: readErrors }, options || {}));
  }

  function libraryMutation(path, method, body, expectedStatus, errorContract) {
    if (!beginResourceMutation()) return Promise.reject(new APIError(0, "resource_mutation_busy", "resource mutation is busy", null));
    const options = { method: method, expectedStatus: expectedStatus, jsonResponse: true, errorContract: errorContract };
    if (body !== undefined) {
      options.headers = { "Content-Type": "application/json" };
      options.body = JSON.stringify(body);
    }
    return authenticatedAPIRequest(path, options).finally(function () { endResourceMutation(); });
  }

  const shareMutationErrors = Object.freeze({ 400: ["invalid_request"], 401: ["unauthenticated"], 403: ["permission_denied"], 404: ["not_found"], 429: ["rate_limited"], 500: ["internal_error"], 503: ["service_unavailable"] });

  function validShareInput(input) {
    return input && typeof input === "object" && !Array.isArray(input) && Object.keys(input).sort().join("\n") === "expires_at\nmax_downloads\ntarget_id\ntarget_type" &&
      (input.target_type === "resource" || input.target_type === "folder") && validID(input.target_id) && typeof input.expires_at === "string" &&
      /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z$/.test(input.expires_at) && !Number.isNaN(Date.parse(input.expires_at)) &&
      (input.max_downloads === null || validID(input.max_downloads));
  }

  window.gfsShareAPI = Object.freeze({
    policy: function () { return authenticatedAPIRequest("/api/v1/me/policy", { expectedStatus: 200, jsonResponse: true, errorContract: collectionErrors }); },
    list: function (beforeID) {
      if (!(beforeID === null || validID(beforeID))) return Promise.reject(new Error("invalid Share cursor"));
      const query = new URLSearchParams({ limit: "20" });
      if (beforeID !== null) query.set("before_id", String(beforeID));
      return authenticatedAPIRequest("/api/v1/shares?" + query.toString(), { expectedStatus: 200, jsonResponse: true, errorContract: collectionErrors });
    },
    create: function (input) { return validShareInput(input) ? libraryMutation("/api/v1/shares", "POST", input, 201, shareMutationErrors) : Promise.reject(new Error("invalid Share request")); },
    revoke: function (shareID) { return validID(shareID) ? libraryMutation("/api/v1/shares/" + shareID, "DELETE", undefined, 200, shareMutationErrors) : Promise.reject(new Error("invalid Share ID")); }
  });

  function openShareTarget(type, id, name) {
    if ((type !== "resource" && type !== "folder") || !validID(id) || !(name === null || typeof name === "string" && name.length > 0)) throw new Error("invalid Share target");
    window.dispatchEvent(new CustomEvent("gfs:share-open", { detail: Object.freeze({ targetType: type, targetID: id, name: name }) }));
  }

  window.gfsLibraryAPI = Object.freeze({
    root: function () { return libraryJSON("/api/v1/folders/root", { errorContract: collectionErrors }); },
    listFolders: function (parentID) { return validID(parentID) ? libraryJSON("/api/v1/folders?parent_id=" + parentID) : Promise.reject(new Error("invalid folder ID")); },
    getFolder: function (folderID) { return validID(folderID) ? libraryJSON("/api/v1/folders/" + folderID) : Promise.reject(new Error("invalid folder ID")); },
    createFolder: function (input) { return libraryMutation("/api/v1/folders", "POST", input, 201, createErrors); },
    replaceFolder: function (folderID, input) { return validID(folderID) ? libraryMutation("/api/v1/folders/" + folderID, "PUT", input, 200, createErrors) : Promise.reject(new Error("invalid folder ID")); },
    listResources: function (query) { return validLibraryQuery(query) ? libraryJSON("/api/v1/resources?" + query) : Promise.reject(new Error("invalid Resource query")); },
    getResource: function (resourceID) { return validID(resourceID) ? libraryJSON("/api/v1/resources/" + resourceID) : Promise.reject(new Error("invalid Resource ID")); },
    replaceResource: function (resourceID, input) { return validID(resourceID) ? libraryMutation("/api/v1/resources/" + resourceID, "PUT", input, 200, createErrors) : Promise.reject(new Error("invalid Resource ID")); },
    patchResource: function (resourceID, input) {
      const valid = input && typeof input === "object" && !Array.isArray(input) && (input.action === "move" ?
        Object.keys(input).sort().join("\n") === "action\nfolder_id" && validID(input.folder_id) :
        (input.action === "add_tags" || input.action === "remove_tags") && Object.keys(input).sort().join("\n") === "action\ntag_ids" &&
        Array.isArray(input.tag_ids) && input.tag_ids.length > 0 && input.tag_ids.length <= 100 && input.tag_ids.every(function (id, i) { return validID(id) && (i === 0 || id > input.tag_ids[i - 1]); }));
      return validID(resourceID) && valid ? libraryMutation("/api/v1/resources/" + resourceID, "PATCH", input, 200, createErrors) : Promise.reject(new Error("invalid Resource patch"));
    },
    getPublication: function (resourceID) { return validID(resourceID) ? libraryJSON("/api/v1/resources/" + resourceID + "/publication") : Promise.reject(new Error("invalid Resource ID")); },
    publish: function (resourceID) { return validID(resourceID) ? libraryMutation("/api/v1/resources/" + resourceID + "/publication", "POST", undefined, 201, createErrors) : Promise.reject(new Error("invalid Resource ID")); },
    unpublish: function (publicationID) { return validID(publicationID) ? libraryMutation("/api/v1/publications/" + publicationID + "/unpublish", "POST", undefined, 200, createErrors) : Promise.reject(new Error("invalid Publication ID")); },
    republish: function (publicationID) { return validID(publicationID) ? libraryMutation("/api/v1/publications/" + publicationID + "/republish", "POST", undefined, 200, createErrors) : Promise.reject(new Error("invalid Publication ID")); },
    rotatePublication: function (publicationID) { return validID(publicationID) ? libraryMutation("/api/v1/publications/" + publicationID + "/rotate", "POST", undefined, 200, createErrors) : Promise.reject(new Error("invalid Publication ID")); },
    recycle: function (resourceID) {
      if (!validID(resourceID)) return Promise.reject(new Error("invalid recycle request"));
      if (!beginResourceMutation()) return Promise.reject(new APIError(0, "resource_mutation_busy", "resource mutation is busy", null));
      return authenticatedAPIRequest("/api/v1/resources/" + resourceID, { method: "DELETE", expectedStatus: 204, emptyResponse: true, errorContract: createErrors }).finally(function () { endResourceMutation(); });
    },
    listTags: function () { return libraryJSON("/api/v1/tags", { errorContract: collectionErrors }); },
    getTag: function (tagID) { return validID(tagID) ? libraryJSON("/api/v1/tags/" + tagID) : Promise.reject(new Error("invalid Tag ID")); },
    createTag: function (input) { return libraryMutation("/api/v1/tags", "POST", input, 201, tagCreateErrors); },
    replaceTag: function (tagID, input) { return validID(tagID) ? libraryMutation("/api/v1/tags/" + tagID, "PUT", input, 200, createErrors) : Promise.reject(new Error("invalid Tag ID")); },
    deleteTag: function (tagID) { return validID(tagID) ? libraryMutation("/api/v1/tags/" + tagID, "DELETE", undefined, 200, tagDeleteErrors) : Promise.reject(new Error("invalid Tag ID")); },
    downloadURL: function (resourceID) { if (!validID(resourceID)) throw new Error("invalid Resource ID"); return "/resources/" + resourceID + "/download"; },
    openShares: function (resource) { if (!resource || !validID(resource.id) || resource.state !== "active") throw new Error("invalid Resource"); openShareTarget("resource", resource.id, resource.name); },
    openFolderShares: function (folder) { if (!folder || !validID(folder.id)) throw new Error("invalid Folder"); openShareTarget("folder", folder.id, folder.name); }
  });

  async function recycleMutation(resourceID, action) {
    if (!Number.isSafeInteger(resourceID) || resourceID <= 0 || state.loggingOut || !state.authenticated) {
      throw new Error("invalid recycle request");
    }
    if (!beginResourceMutation()) {
      throw new APIError(0, "resource_mutation_busy", "resource mutation is busy", null);
    }
    try {
      return await authenticatedAPIRequest("/api/v1/resources/" + resourceID + "/" + action, {
        method: "POST",
        expectedStatus: action === "restore" ? 204 : 202,
        emptyResponse: true,
        errorContract: createErrors
      });
    } finally {
      endResourceMutation();
    }
  }

  window.gfsRecycleAPI = Object.freeze({
    list: function (cursor) {
      if (!(cursor === null || typeof cursor === "string" && cursor.length > 0 && cursor.length <= 4096) || state.loggingOut || !state.authenticated) {
        return Promise.reject(new Error("invalid recycle cursor"));
      }
      const query = new URLSearchParams({ state: "recycled", limit: "20" });
      if (cursor !== null) query.set("cursor", cursor);
      return authenticatedAPIRequest("/api/v1/resources?" + query.toString(), { expectedStatus: 200, jsonResponse: true, errorContract: readErrors });
    },
    get: function (resourceID) {
      if (!Number.isSafeInteger(resourceID) || resourceID <= 0 || state.loggingOut || !state.authenticated) {
        return Promise.reject(new Error("invalid recycle resource ID"));
      }
      return authenticatedAPIRequest("/api/v1/resources/" + resourceID, { expectedStatus: 200, jsonResponse: true, errorContract: readErrors });
    },
    restore: function (resourceID) { return recycleMutation(resourceID, "restore"); },
    purge: function (resourceID) { return recycleMutation(resourceID, "purge"); },
    refreshActive: function (resource) {
      if (!resource || !Number.isSafeInteger(resource.id) || resource.id <= 0 || resource.state !== "active") {
        throw new Error("invalid active resource");
      }
      window.dispatchEvent(new CustomEvent("gfs:library-resource-restored", { detail: { resource: resource } }));
      window.dispatchEvent(new Event("gfs:resources-changed"));
    }
  });

  function textValue(value, fallback) {
    if (value === undefined || value === null || value === "") {
      return fallback;
    }
    return String(value);
  }

  function extractUser(payload) {
    let user = payload;
    if (payload && payload.user) {
      user = payload.user;
    } else if (payload && payload.session && payload.session.user) {
      user = payload.session.user;
    } else if (payload && payload.session) {
      user = payload.session;
    }
    if (!user || typeof user !== "object" || typeof user.username !== "string" || !user.username || !["admin", "user"].includes(user.role)) throw new APIError(200, "response_contract_mismatch", "invalid authentication response", null);
    return {
      username: textValue(user.username || user.display_name || user.name, translate("account.fallback")),
      role: textValue(user.role, "")
    };
  }

  function clearHTTPListenerFields() {
    elements.httpListenerPassword.value = "";
    elements.httpListenerConfirmation.value = "";
  }

  function hideHTTPListenerControl() {
    state.httpListener = null;
    elements.httpListenerPanel.hidden = true;
    elements.httpListenerForm.hidden = false;
    elements.httpListenerForm.setAttribute("aria-busy", "false");
    clearHTTPListenerFields();
    setStatus(elements.httpListenerStatus, "");
  }

  function disableHTTPListenerControl() {
    state.httpListener = null;
    elements.httpListenerPanel.hidden = false;
    elements.httpListenerForm.hidden = true;
    elements.httpListenerBadge.textContent = translate("listener.unavailable");
    delete elements.httpListenerBadge.dataset.state;
    elements.httpListenerDesired.textContent = translate("common.unknown");
    elements.httpListenerEffective.textContent = translate("common.unknown");
    elements.httpListenerVersion.textContent = translate("common.unknown");
    elements.httpListenerUpdated.textContent = translate("common.unknown");
    clearHTTPListenerFields();
  }

  function clearSetupFields() {
    elements.setupUsername.value = "";
    elements.setupPassword.value = "";
    elements.setupPasswordConfirm.value = "";
    elements.setupToken.value = "";
  }

  function showSetup() {
    state.sessionEpoch++;
    state.authenticated = false;
    state.loggingOut = false;
    window.dispatchEvent(new CustomEvent("gfs:session", { detail: { authenticated: false, public: false } }));
    elements.setupLoading.hidden = true;
    elements.loginView.hidden = true;
    elements.appView.hidden = true;
    elements.setupView.hidden = false;
    setTranslatedStatus(elements.setupStatus, "setup.enterDetails");
  }

  function showLogin(message, tone, messageKey) {
    state.sessionEpoch++;
    state.authenticated = false;
    state.loggingOut = false;
    window.dispatchEvent(new CustomEvent("gfs:session", { detail: { authenticated: false, public: true } }));
    state.accountRole = "";
    delete document.body.dataset.role;
    elements.setupLoading.hidden = true;
    elements.setupView.hidden = true;
    elements.appView.hidden = true;
    elements.loginView.hidden = false;
    elements.password.value = "";
    setStatus(elements.workspaceStatus, "");
    hideHTTPListenerControl();
    if (messageKey) {
      setTranslatedStatus(elements.loginStatus, messageKey, null, tone || "error");
    } else if (message) {
      setStatus(elements.loginStatus, message, tone || "error");
    } else {
      setTranslatedStatus(elements.loginStatus, "login.continue", null, tone || "");
    }
  }

  function showApp(user) {
    state.sessionEpoch++;
    state.authenticated = true;
    state.loggingOut = false;
    state.accountRole = user.role;
    document.body.dataset.role = user.role;
    elements.accountName.textContent = user.username;
    elements.setupLoading.hidden = true;
    elements.setupView.hidden = true;
    elements.loginView.hidden = true;
    elements.appView.hidden = false;
    setStatus(elements.loginStatus, "");
    window.dispatchEvent(new CustomEvent("gfs:session", { detail: { authenticated: true, public: false, role: user.role } }));
  }

  function reportError(error, node) {
    if (error instanceof APIError && error.status === 401 && error.code === "authentication_failed" && state.authenticated) {
      showLogin("", "error", "login.sessionEnded");
      return;
    }
    if (error instanceof LocalizedError) {
      setTranslatedStatus(node, error.key, error.values, "error");
      return;
    }
    if (error instanceof APIError) {
      if (error.code === "commit_unknown") {
        const resourceID = error.payload && error.payload.reconciliation && error.payload.reconciliation.resource_id;
        const validID = Number.isSafeInteger(resourceID) && resourceID > 0;
        setTranslatedStatus(node, validID ? "error.commit_unknownWithID" : "error.commit_unknown", { id: resourceID }, "error");
        return;
      }
      const key = translations.en["error." + error.code] === undefined ? "error.requestFailed" : "error." + error.code;
      setTranslatedStatus(node, key, { status: error.status }, "error");
      return;
    }
    setTranslatedStatus(node, "error.generic", null, "error");
  }

  function formatBytes(value) {
    const bytes = Number(value);
    if (!Number.isFinite(bytes) || bytes < 0) {
      return translate("resources.sizeUnavailable");
    }
    if (bytes < 1024) {
      return bytes + " B";
    }
    const units = ["KB", "MB", "GB", "TB"];
    let amount = bytes;
    let unit = -1;
    do {
      amount /= 1024;
      unit += 1;
    } while (amount >= 1024 && unit < units.length - 1);
    const precision = amount >= 10 ? 1 : 2;
    return amount.toFixed(precision).replace(/\.0+$|(?<=\.[0-9])0$/, "") + " " + units[unit];
  }

  function formatTime(value, fallback) {
    if (!value) {
      return fallback;
    }
    const parsed = new Date(value);
    if (Number.isNaN(parsed.getTime())) {
      return textValue(value, fallback);
    }
    return parsed.toLocaleString(locale, {
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit"
    });
  }

  function normalizeHTTPListener(raw) {
    if (!raw || raw.contract_version !== 1 || raw.controllable !== true ||
        (raw.desired_state !== "enabled" && raw.desired_state !== "disabled") ||
        (raw.effective_state !== "enabled" && raw.effective_state !== "disabled") ||
        typeof raw.state_version !== "string" || !/^[1-9][0-9]*$/.test(raw.state_version) ||
        typeof raw.updated_at !== "string" || Number.isNaN(new Date(raw.updated_at).getTime())) {
      throw new LocalizedError("listener.invalidResponse");
    }
    return {
      contractVersion: raw.contract_version,
      desiredState: raw.desired_state,
      effectiveState: raw.effective_state,
      stateVersion: raw.state_version,
      updatedAt: raw.updated_at
    };
  }

  function renderHTTPListenerControl(listener) {
    state.httpListener = listener;
    elements.httpListenerPanel.hidden = false;
    const converged = listener.desiredState === listener.effectiveState;
    elements.httpListenerForm.hidden = !converged;
    if (!converged) {
      clearHTTPListenerFields();
    } else {
      const enabling = listener.desiredState === "disabled";
      elements.httpListenerPhrase.textContent = enabling ? enableHTTPConfirmation : disableHTTPConfirmation;
      elements.httpListenerConfirmation.value = "";
      elements.httpListenerButton.className = "button " + (enabling ? "button-danger" : "button-secondary") + " button-wide";
    }
    localizeHTTPListenerControl(listener);
  }

  function localizeHTTPListenerControl(listener) {
    elements.httpListenerDesired.textContent = translate("listener." + listener.desiredState);
    elements.httpListenerEffective.textContent = translate("listener." + listener.effectiveState);
    elements.httpListenerVersion.textContent = listener.stateVersion;
    elements.httpListenerUpdated.textContent = formatTime(listener.updatedAt, translate("common.unknown"));
    elements.httpListenerBadge.textContent = translate(listener.effectiveState === "enabled" ? "listener.exposed" : "listener.closed");
    elements.httpListenerBadge.dataset.state = listener.effectiveState;

    const converged = listener.desiredState === listener.effectiveState;
    if (!converged) {
      elements.httpListenerRisk.textContent = translate("listener.divergedRisk");
      setTranslatedStatus(elements.httpListenerStatus, "listener.restartRequired", null, "error");
      return;
    }

    const enabling = listener.desiredState === "disabled";
    elements.httpListenerButton.textContent = translate(enabling ? "listener.enableButton" : "listener.disableButton");
    elements.httpListenerRisk.textContent = enabling
      ? translate("listener.enableRisk")
      : translate("listener.disableRisk");
  }

  async function loadHTTPListenerControl(options) {
    const input = options || {};
    if (!state.authenticated || state.accountRole !== "admin" || location.protocol !== "https:") {
      hideHTTPListenerControl();
      return;
    }
    if (!input.quiet) {
      setTranslatedStatus(elements.httpListenerStatus, "listener.checking");
    }
    try {
      const payload = await authenticatedAPIRequest("/admin/listeners/http");
      renderHTTPListenerControl(normalizeHTTPListener(payload));
      if (!input.preserveStatus) {
        setTranslatedStatus(elements.httpListenerStatus, "listener.httpsOnly");
      }
    } catch (error) {
      if (error instanceof APIError && (error.status === 403 || error.status === 404)) {
        hideHTTPListenerControl();
        return;
      }
      disableHTTPListenerControl();
      if (!input.preserveStatus) {
        reportError(error, elements.httpListenerStatus);
      }
    }
  }

  function beginResourceMutation() {
    if (state.resourceBusy) {
      return false;
    }
    state.resourceBusy = true;
    updateLogoutButton();
    return true;
  }

  function endResourceMutation() {
    state.resourceBusy = false;
    updateLogoutButton();
    window.dispatchEvent(new Event("gfs:resource-idle"));
  }

  let setupUncertain = false;
  async function recheckSetup() {
    if (elements.setupRecheck.disabled) return;
    elements.setupRecheck.disabled = true;
    try {
      const status = await api("/setup/status", { expectedStatus: 200, jsonResponse: true });
      if (status && status.installed === true && typeof status.setup_available === "boolean") {
        clearSetupFields(); elements.setupRecheck.hidden = true;
        showLogin("", "success", "setup.complete"); elements.username.focus();
      } else setTranslatedStatus(elements.setupStatus, "setup.uncertain", null, "error");
    } catch { setTranslatedStatus(elements.setupStatus, "setup.uncertain", null, "error"); }
    finally { elements.setupRecheck.disabled = false; }
  }
  elements.setupRecheck.addEventListener("click", recheckSetup);
  elements.setupForm.addEventListener("submit", async function (event) {
    event.preventDefault();
    if (elements.setupButton.disabled || setupUncertain) return;
    if (elements.setupPassword.value !== elements.setupPasswordConfirm.value) {
      setTranslatedStatus(elements.setupStatus, "setup.passwordMismatch", null, "error");
      elements.setupPasswordConfirm.focus();
      return;
    }
    if (!/^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(elements.setupToken.value)) {
      setTranslatedStatus(elements.setupStatus, "setup.invalidToken", null, "error");
      elements.setupToken.focus();
      return;
    }
    elements.setupButton.disabled = true;
    elements.setupButton.textContent = translate("setup.creatingButton");
    setTranslatedStatus(elements.setupStatus, "setup.initializing");
    try {
      const payload = await api("/bootstrap", {
        method: "POST",
        csrf: false,
        expectedStatus: 201,
        jsonResponse: true,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          username: elements.setupUsername.value,
          password: elements.setupPassword.value,
          bootstrap_secret: elements.setupToken.value
        })
      });
      extractUser(payload);
      clearSetupFields();
      showLogin("", "success", "setup.complete");
      elements.username.focus();
    } catch (error) {
      if (error instanceof APIError && error.status === 409) {
        clearSetupFields();
        showLogin("", "error", "setup.alreadyComplete");
        elements.username.focus();
      } else {
        reportError(error, elements.setupStatus);
        if (!(error instanceof APIError) || error.status >= 500 || error.code === "response_contract_mismatch") {
          setupUncertain = true;
          elements.setupRecheck.hidden = false;
          setTranslatedStatus(elements.setupStatus, "setup.uncertain", null, "error");
          await recheckSetup();
        }
      }
    } finally {
      elements.setupPassword.value = "";
      elements.setupPasswordConfirm.value = "";
      elements.setupToken.value = "";
      elements.setupButton.disabled = setupUncertain;
      elements.setupButton.textContent = translate("setup.createButton");
    }
  });

  for (const switcher of elements.languageSwitchers) {
    for (const button of switcher.querySelectorAll("[data-locale]")) {
      button.addEventListener("click", function () {
        applyLocale(button.dataset.locale);
      });
    }
  }
  window.addEventListener("gfs:locale-request", function (event) {
    applyLocale(event.detail && event.detail.locale);
  });

  elements.loginForm.addEventListener("submit", async function (event) {
    event.preventDefault();
    if (elements.loginButton.disabled) return;
    elements.loginButton.disabled = true;
    elements.loginButton.textContent = translate("login.signingInButton");
    setTranslatedStatus(elements.loginStatus, "login.starting");
    try {
      const begin = await api("/auth/login/begin", { method: "POST", csrf: false, expectedStatus: 201, jsonResponse: true });
      if (!begin || Object.keys(begin).sort().join(",") !== "csrf_token,expires_at" || typeof begin.csrf_token !== "string" || !/^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(begin.csrf_token) || begin.csrf_token !== cookieValue(csrfCookieName) || typeof begin.expires_at !== "string" || !Number.isFinite(Date.parse(begin.expires_at))) throw new APIError(201, "response_contract_mismatch", "invalid pre-authentication response", null);
      const payload = await api("/auth/login", {
        method: "POST",
        expectedStatus: 200,
        jsonResponse: true,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          username: elements.username.value,
          password: elements.password.value
        })
      });
      elements.password.value = "";
      showApp(extractUser(payload));
      await loadHTTPListenerControl();
    } catch (error) {
      elements.password.value = "";
      reportError(error, elements.loginStatus);
    } finally {
      elements.loginButton.disabled = false;
      elements.loginButton.textContent = translate("login.button");
    }
  });

  elements.logoutButton.addEventListener("click", async function () {
    if (state.tokenBusy || state.uploadBusy || state.recycleBusy || state.libraryBusy || state.resourceBusy) {
      return;
    }
    state.loggingOut = true;
    updateLogoutButton();
    try {
      await api("/auth/logout", { method: "POST" });
      showLogin("");
      elements.username.focus();
    } catch (error) {
      if (error instanceof APIError && error.status === 401) {
        showLogin("", "error", "login.sessionEnded");
      } else {
        reportError(error, elements.workspaceStatus);
      }
    } finally {
      state.loggingOut = false;
      updateLogoutButton();
    }
  });

  elements.httpListenerForm.addEventListener("submit", async function (event) {
    event.preventDefault();
    const listener = state.httpListener;
    if (!listener || listener.desiredState !== listener.effectiveState) {
      elements.httpListenerPassword.value = "";
      setTranslatedStatus(elements.httpListenerStatus, "listener.refreshRequired", null, "error");
      return;
    }
    const desiredState = listener.desiredState === "disabled" ? "enabled" : "disabled";
    const riskConfirmation = desiredState === "enabled" ? enableHTTPConfirmation : disableHTTPConfirmation;
    if (elements.httpListenerConfirmation.value !== riskConfirmation) {
      elements.httpListenerPassword.value = "";
      setTranslatedStatus(elements.httpListenerStatus, "listener.confirmationMismatch", null, "error");
      elements.httpListenerConfirmation.focus();
      return;
    }
    if (!elements.httpListenerPassword.value) {
      setTranslatedStatus(elements.httpListenerStatus, "listener.passwordRequired", null, "error");
      elements.httpListenerPassword.focus();
      return;
    }

    elements.httpListenerButton.disabled = true;
    elements.httpListenerForm.setAttribute("aria-busy", "true");
    setTranslatedStatus(elements.httpListenerStatus, desiredState === "enabled" ? "listener.preparing" : "listener.draining");
    try {
      const payload = await authenticatedAPIRequest("/admin/listeners/http", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          contract_version: listener.contractVersion,
          desired_state: desiredState,
          expected_version: listener.stateVersion,
          current_password: elements.httpListenerPassword.value,
          risk_confirmation: riskConfirmation
        })
      });
      clearHTTPListenerFields();
      const updated = normalizeHTTPListener(payload);
      renderHTTPListenerControl(updated);
      if (updated.desiredState === updated.effectiveState) {
        setTranslatedStatus(elements.httpListenerStatus, desiredState === "enabled" ? "listener.enabledSuccess" : "listener.disabledSuccess", null, "success");
      }
    } catch (error) {
      clearHTTPListenerFields();
      reportError(error, elements.httpListenerStatus);
      if (state.authenticated) {
        await loadHTTPListenerControl({ quiet: true, preserveStatus: true });
      }
    } finally {
      elements.httpListenerButton.disabled = false;
      elements.httpListenerForm.setAttribute("aria-busy", "false");
    }
  });

  async function initialize() {
    if (/^\/s\/gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(location.pathname)) {
      elements.setupLoading.hidden = true;
      elements.skipLink.hidden = true;
      return;
    }
    if (/^\/r\/[A-Za-z0-9_-]{43}$/.test(location.pathname)) {
      elements.setupLoading.hidden = true;
      return;
    }
    try {
      const setup = await api("/setup/status");
      if (setup && setup.installed === false && setup.setup_available === true) {
        showSetup();
        elements.setupUsername.focus();
        return;
      }
      if (!setup || setup.installed !== true) {
        showLogin("", "error", "setup.unavailable");
        return;
      }
      const payload = await api("/auth/session");
      showApp(extractUser(payload));
      await loadHTTPListenerControl();
    } catch (error) {
      if (error instanceof APIError && error.status === 401) {
        showLogin("");
      } else {
        showLogin("", "error", "login.statusUnavailable");
      }
    }
  }

  applyLocale("zh-CN");
  initialize();
}, { once: true });
