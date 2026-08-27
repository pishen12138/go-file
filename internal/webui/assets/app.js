(function () {
  "use strict";

  const csrfCookieName = location.protocol === "http:" ? "gfs_insecure_http_csrf" : "__Host-gfs_csrf";
  const pageSize = 20;
  const enableHTTPConfirmation = "ENABLE_CLEARTEXT_HTTP_EXPOSURE_V1";
  const disableHTTPConfirmation = "DISABLE_HTTP_AND_CONTINUE_VIA_HTTPS_V1";
  const translations = {
    "zh-CN": {
      "page.title": "GFS 文件中转台",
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
      "resources.deleteConfirm": "确定要永久删除“{name}”及其全部分享吗？",
      "resources.deleting": "正在删除 {name}...",
      "resources.deleted": "资源已删除。",
      "listener.sequence": "03 / 网络暴露",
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
      "share.sequence": "分享控制",
      "share.title": "资源分享",
      "share.closeLabel": "关闭分享控制",
      "share.createTitle": "创建新链接",
      "share.expiry": "有效期",
      "share.optional": "可选",
      "share.createButton": "创建分享",
      "share.oneTimeLabel": "请立即复制 / 仅显示一次",
      "share.urlLabel": "一次性分享地址",
      "share.copyURL": "复制地址",
      "share.copyingButton": "正在复制...",
      "share.copiedButton": "已复制",
      "share.issuedTitle": "已创建的分享",
      "share.loadMore": "加载更早的分享",
      "share.empty": "此资源尚未创建分享。",
      "share.item": "分享 #{id}",
      "share.timeline": "创建于 {created} / 到期时间 {expires}",
      "share.createdUnknown": "未知时间",
      "share.neverExpires": "永不过期",
      "share.revoked": "已撤销",
      "share.revoke": "撤销",
      "share.loading": "正在加载分享...",
      "share.loadingOlder": "正在加载更早的分享...",
      "share.count": "共 {count} 个分享",
      "share.countOne": "共 {count} 个分享",
      "share.countOther": "共 {count} 个分享",
      "share.revokeConfirm": "确定立即撤销分享 #{id} 吗？",
      "share.revoking": "正在撤销分享...",
      "share.revokedSuccess": "分享已撤销。",
      "share.expiryInvalid": "请选择将来的到期时间，或留空。",
      "share.creating": "正在创建分享...",
      "share.created": "分享已创建。关闭此面板前请复制地址。",
      "share.missingURL": "分享已创建，但服务未返回一次性地址。",
      "share.copySuccess": "地址已复制。它不会出现在分享列表中。",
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
      "resources.deleteConfirm": "Permanently delete “{name}” and its shares?",
      "resources.deleting": "Deleting {name}...",
      "resources.deleted": "Resource deleted.",
      "listener.sequence": "03 / NETWORK EXPOSURE",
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
      "share.sequence": "SHARE CONTROL",
      "share.title": "Resource shares",
      "share.closeLabel": "Close share controls",
      "share.createTitle": "Issue a new link",
      "share.expiry": "Expiry",
      "share.optional": "optional",
      "share.createButton": "Create share",
      "share.oneTimeLabel": "COPY NOW / SHOWN ONLY THIS TIME",
      "share.urlLabel": "One-time share URL",
      "share.copyURL": "Copy URL",
      "share.copyingButton": "Copying...",
      "share.copiedButton": "Copied",
      "share.issuedTitle": "Issued shares",
      "share.loadMore": "Load older shares",
      "share.empty": "No shares have been issued for this resource.",
      "share.item": "Share #{id}",
      "share.timeline": "Created {created} / Expires {expires}",
      "share.createdUnknown": "at an unknown time",
      "share.neverExpires": "never",
      "share.revoked": "Revoked",
      "share.revoke": "Revoke",
      "share.loading": "Loading shares...",
      "share.loadingOlder": "Loading older shares...",
      "share.count": "{count} issued shares",
      "share.countOne": "{count} issued share",
      "share.countOther": "{count} issued shares",
      "share.revokeConfirm": "Revoke share #{id} now?",
      "share.revoking": "Revoking share...",
      "share.revokedSuccess": "Share revoked.",
      "share.expiryInvalid": "Choose a future expiry or leave it blank.",
      "share.creating": "Creating share...",
      "share.created": "Share created. Copy its URL before closing this panel.",
      "share.missingURL": "Share created, but no one-time URL was returned.",
      "share.copySuccess": "URL copied. It will not appear in the share list.",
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
    uploadForm: document.getElementById("upload-form"),
    uploadButton: document.getElementById("upload-button"),
    uploadStatus: document.getElementById("upload-status"),
    fileInput: document.getElementById("file-input"),
    fileSummary: document.getElementById("file-summary"),
    dropZone: document.getElementById("drop-zone"),
    resourceList: document.getElementById("resource-list"),
    resourceStatus: document.getElementById("resource-status"),
    refreshButton: document.getElementById("refresh-button"),
    loadMoreButton: document.getElementById("load-more-button"),
    shareDialog: document.getElementById("share-dialog"),
    shareDialogTitle: document.getElementById("share-dialog-title"),
    shareResourceName: document.getElementById("share-resource-name"),
    closeShareButton: document.getElementById("close-share-button"),
    shareForm: document.getElementById("share-form"),
    shareExpiry: document.getElementById("share-expiry"),
    createShareButton: document.getElementById("create-share-button"),
    shareCreateStatus: document.getElementById("share-create-status"),
    oneTimeShare: document.getElementById("one-time-share"),
    oneTimeURL: document.getElementById("one-time-url"),
    copyShareButton: document.getElementById("copy-share-button"),
    shareList: document.getElementById("share-list"),
    shareListStatus: document.getElementById("share-list-status"),
    refreshSharesButton: document.getElementById("refresh-shares-button"),
    loadMoreSharesButton: document.getElementById("load-more-shares-button"),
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
    resources: [],
    beforeID: "",
    hasMore: false,
    selectedFile: null,
    selectedResource: null,
    oneTimeURL: "",
    shares: [],
    shareBeforeID: "",
    sharesHaveMore: false,
    accountRole: "",
    httpListener: null,
    copyButtonState: "idle"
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

  function localizeResourceDate(node) {
    node.textContent = formatTime(node.dataset.resourceCreatedAt, translate("resources.dateUnavailable"));
  }

  function localizeShareTimeline(node) {
    node.textContent = translate("share.timeline", {
      created: formatTime(node.dataset.shareCreatedAt, translate("share.createdUnknown")),
      expires: formatTime(node.dataset.shareExpiresAt, translate("share.neverExpires"))
    });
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
    for (const node of document.querySelectorAll("[data-resource-created-at]")) {
      localizeResourceDate(node);
    }
    for (const node of document.querySelectorAll("[data-share-created-at]")) {
      localizeShareTimeline(node);
    }
    if (state.httpListener) {
      localizeHTTPListenerControl(state.httpListener);
    }
    if (state.selectedFile) {
      elements.fileSummary.textContent = state.selectedFile.name + " / " + formatBytes(state.selectedFile.size);
    }
    if (elements.setupButton.disabled) {
      elements.setupButton.textContent = translate("setup.creatingButton");
    }
    if (elements.loginButton.disabled) {
      elements.loginButton.textContent = translate("login.signingInButton");
    }
    if (elements.uploadButton.disabled) {
      elements.uploadButton.textContent = translate("upload.uploadingButton");
    }
    if (state.copyButtonState !== "idle") {
      elements.copyShareButton.textContent = translate(state.copyButtonState === "copied" ? "share.copiedButton" : "share.copyingButton");
    }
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
    if (response.status !== 204) {
      const text = await response.text();
      if (text) {
        try {
          payload = JSON.parse(text);
        } catch (_error) {
          payload = null;
        }
      }
    }
    if (!response.ok) {
      throw new APIError(response.status, responseErrorCode(payload), responseErrorMessage(payload, response.status), payload);
    }
    return payload;
  }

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
    if (!user || typeof user !== "object") {
      return { username: translate("account.fallback") };
    }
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

  function closeShareDialog() {
    if (elements.shareDialog.open && typeof elements.shareDialog.close === "function") {
      elements.shareDialog.close();
    } else {
      elements.shareDialog.removeAttribute("open");
    }
    clearTransientShare();
    state.selectedResource = null;
    state.shares = [];
    state.shareBeforeID = "";
    state.sharesHaveMore = false;
  }

  function clearTransientShare() {
    state.oneTimeURL = "";
    state.copyButtonState = "idle";
    elements.oneTimeURL.textContent = "";
    elements.oneTimeShare.hidden = true;
    elements.copyShareButton.disabled = false;
    elements.copyShareButton.textContent = translate("share.copyURL");
    setStatus(elements.shareCreateStatus, "");
  }

  function clearSetupFields() {
    elements.setupUsername.value = "";
    elements.setupPassword.value = "";
    elements.setupPasswordConfirm.value = "";
    elements.setupToken.value = "";
  }

  function showSetup() {
    state.authenticated = false;
    elements.setupLoading.hidden = true;
    elements.loginView.hidden = true;
    elements.appView.hidden = true;
    elements.setupView.hidden = false;
    setTranslatedStatus(elements.setupStatus, "setup.enterDetails");
  }

  function showLogin(message, tone, messageKey) {
    state.authenticated = false;
    state.resources = [];
    state.beforeID = "";
    state.hasMore = false;
    state.selectedFile = null;
    state.accountRole = "";
    elements.setupLoading.hidden = true;
    elements.setupView.hidden = true;
    elements.appView.hidden = true;
    elements.loginView.hidden = false;
    elements.password.value = "";
    elements.resourceList.replaceChildren();
    resetSelectedFile();
    hideHTTPListenerControl();
    if (elements.shareDialog.open) {
      closeShareDialog();
    }
    if (messageKey) {
      setTranslatedStatus(elements.loginStatus, messageKey, null, tone || "error");
    } else if (message) {
      setStatus(elements.loginStatus, message, tone || "error");
    } else {
      setTranslatedStatus(elements.loginStatus, "login.continue", null, tone || "");
    }
  }

  function showApp(user) {
    state.authenticated = true;
    state.accountRole = user.role;
    elements.accountName.textContent = user.username;
    elements.setupLoading.hidden = true;
    elements.setupView.hidden = true;
    elements.loginView.hidden = true;
    elements.appView.hidden = false;
    setStatus(elements.loginStatus, "");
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
      const payload = await api("/admin/listeners/http");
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

  function makeElement(tag, className, text) {
    const node = document.createElement(tag);
    if (className) {
      node.className = className;
    }
    if (text !== undefined) {
      node.textContent = text;
    }
    return node;
  }

  function makeTranslatedElement(tag, className, key, values) {
    const node = makeElement(tag, className);
    setTranslatedText(node, key, values);
    return node;
  }

  function resourceCollection(payload) {
    if (Array.isArray(payload)) {
      return payload;
    }
    if (payload && Array.isArray(payload.resources)) {
      return payload.resources;
    }
    if (payload && Array.isArray(payload.items)) {
      return payload.items;
    }
    if (payload && Array.isArray(payload.data)) {
      return payload.data;
    }
    return [];
  }

  function normalizeResource(raw) {
    if (!raw || typeof raw !== "object") {
      return null;
    }
    const identifier = raw.id !== undefined ? raw.id : raw.resource_id;
    if (identifier === undefined || identifier === null || String(identifier) === "") {
      return null;
    }
    return {
      id: String(identifier),
      name: textValue(raw.original_filename || raw.filename || raw.name, ""),
      size: raw.size !== undefined ? raw.size : raw.size_bytes,
      contentType: textValue(raw.content_type || raw.mime_type, ""),
      createdAt: raw.created_at || raw.created
    };
  }

  function nextPageState(payload, resources) {
    let next;
    let hasMore;
    if (payload && !Array.isArray(payload)) {
      next = payload.next_before_id;
      if (next === undefined && payload.pagination) {
        next = payload.pagination.next_before_id;
      }
      hasMore = payload.has_more;
      if (hasMore === undefined && payload.pagination) {
        hasMore = payload.pagination.has_more;
      }
    }
    if (next !== undefined && next !== null && String(next) !== "") {
      return { beforeID: String(next), hasMore: hasMore !== false };
    }
    if (hasMore === false) {
      return { beforeID: "", hasMore: false };
    }
    if ((hasMore === true || resources.length === pageSize) && resources.length) {
      return { beforeID: resources[resources.length - 1].id, hasMore: true };
    }
    return { beforeID: "", hasMore: false };
  }

  function renderResources() {
    const fragment = document.createDocumentFragment();
    if (!state.resources.length) {
      const emptyItem = makeElement("li");
      emptyItem.appendChild(makeTranslatedElement("p", "empty-state", "resources.empty"));
      fragment.appendChild(emptyItem);
    } else {
      for (const resource of state.resources) {
        const item = makeElement("li", "resource-row");

        const nameBlock = makeElement("div", "resource-name");
        const resourceName = textValue(resource.name, translate("resources.untitled"));
        nameBlock.appendChild(makeElement("strong", "", resourceName));
        nameBlock.appendChild(makeElement("code", "resource-id", "ID / " + resource.id));

        const metadata = makeElement("div", "resource-meta");
        metadata.appendChild(makeElement("span", "", formatBytes(resource.size)));
        metadata.appendChild(makeElement("span", "", textValue(resource.contentType, translate("resources.unknownType"))));
        const createdAt = makeElement("span");
        createdAt.dataset.resourceCreatedAt = resource.createdAt || "";
        localizeResourceDate(createdAt);
        metadata.appendChild(createdAt);

        const actions = makeElement("div", "resource-actions");
        const download = makeTranslatedElement("a", "button button-secondary", "resources.download");
        download.href = "/resources/" + encodeURIComponent(resource.id) + "/download";
        download.setAttribute("download", resource.name);

        const shares = makeTranslatedElement("button", "button button-secondary", "resources.shares");
        shares.type = "button";
        shares.addEventListener("click", function () {
          openShareDialog(resource);
        });

        const remove = makeTranslatedElement("button", "button button-danger", "resources.delete");
        remove.type = "button";
        remove.addEventListener("click", function () {
          deleteResource(resource, remove);
        });

        actions.append(download, shares, remove);
        item.append(nameBlock, metadata, actions);
        fragment.appendChild(item);
      }
    }
    elements.resourceList.replaceChildren(fragment);
    elements.loadMoreButton.hidden = !state.hasMore;
  }

  async function loadResources(reset) {
    const button = reset ? elements.refreshButton : elements.loadMoreButton;
    button.disabled = true;
    setTranslatedStatus(elements.resourceStatus, reset ? "resources.refreshing" : "resources.loadingOlder");
    try {
      const params = new URLSearchParams();
      if (!reset && state.beforeID) {
        params.set("before_id", state.beforeID);
      }
      params.set("limit", String(pageSize));
      const payload = await api("/resources?" + params.toString());
      const resources = resourceCollection(payload).map(normalizeResource).filter(Boolean);
      if (reset) {
        state.resources = resources;
      } else {
        const existing = new Set(state.resources.map(function (resource) { return resource.id; }));
        state.resources = state.resources.concat(resources.filter(function (resource) {
          return !existing.has(resource.id);
        }));
      }
      const pagination = nextPageState(payload, resources);
      state.beforeID = pagination.beforeID;
      state.hasMore = pagination.hasMore;
      renderResources();
      setTranslatedStatus(elements.resourceStatus, state.resources.length === 1 ? "resources.countOne" : "resources.countOther", { count: state.resources.length });
    } catch (error) {
      reportError(error, elements.resourceStatus);
    } finally {
      button.disabled = false;
    }
  }

  async function deleteResource(resource, button) {
    const resourceName = textValue(resource.name, translate("resources.untitled"));
    if (!window.confirm(translate("resources.deleteConfirm", { name: resourceName }))) {
      return;
    }
    button.disabled = true;
    setTranslatedStatus(elements.resourceStatus, "resources.deleting", { name: resourceName });
    try {
      await api("/resources/" + encodeURIComponent(resource.id), { method: "DELETE" });
      state.resources = state.resources.filter(function (candidate) {
        return candidate.id !== resource.id;
      });
      renderResources();
      setTranslatedStatus(elements.resourceStatus, "resources.deleted", null, "success");
    } catch (error) {
      reportError(error, elements.resourceStatus);
      button.disabled = false;
    }
  }

  function resetSelectedFile() {
    state.selectedFile = null;
    elements.fileInput.value = "";
    elements.fileSummary.textContent = translate("upload.noneSelected");
  }

  function selectFile(file) {
    state.selectedFile = file || null;
    if (!file) {
      elements.fileSummary.textContent = translate("upload.noneSelected");
      return;
    }
    elements.fileSummary.textContent = file.name + " / " + formatBytes(file.size);
    setTranslatedStatus(elements.uploadStatus, "upload.ready");
  }

  function shareCollection(payload) {
    if (Array.isArray(payload)) {
      return payload;
    }
    if (payload && Array.isArray(payload.shares)) {
      return payload.shares;
    }
    if (payload && Array.isArray(payload.items)) {
      return payload.items;
    }
    return [];
  }

  function normalizeShare(raw) {
    if (!raw || typeof raw !== "object") {
      return null;
    }
    const identifier = raw.id !== undefined ? raw.id : raw.share_id;
    if (identifier === undefined || identifier === null || String(identifier) === "") {
      return null;
    }
    return {
      id: String(identifier),
      createdAt: raw.created_at || raw.created,
      expiresAt: raw.expires_at || raw.expiry,
      revoked: Boolean(raw.revoked_at || raw.revoked || raw.status === "revoked")
    };
  }

  function renderShares() {
    const fragment = document.createDocumentFragment();
    if (!state.shares.length) {
      const emptyItem = makeElement("li");
      emptyItem.appendChild(makeTranslatedElement("p", "empty-state", "share.empty"));
      fragment.appendChild(emptyItem);
    } else {
      for (const share of state.shares) {
        const item = makeElement("li", "share-row");
        item.appendChild(makeTranslatedElement("strong", "", "share.item", { id: share.id }));
        const timeline = makeElement("span");
        timeline.dataset.shareCreatedAt = share.createdAt || "";
        timeline.dataset.shareExpiresAt = share.expiresAt || "";
        localizeShareTimeline(timeline);
        item.appendChild(timeline);

        if (share.revoked) {
          item.appendChild(makeTranslatedElement("span", "share-state revoked", "share.revoked"));
        } else {
          const revoke = makeTranslatedElement("button", "button button-danger", "share.revoke");
          revoke.type = "button";
          revoke.addEventListener("click", function () {
            revokeShare(share, revoke);
          });
          item.appendChild(revoke);
        }
        fragment.appendChild(item);
      }
    }
    elements.shareList.replaceChildren(fragment);
    elements.loadMoreSharesButton.hidden = !state.sharesHaveMore;
  }

  async function loadShares(reset) {
    const resource = state.selectedResource;
    if (!resource) {
      return;
    }
    const button = reset ? elements.refreshSharesButton : elements.loadMoreSharesButton;
    button.disabled = true;
    setTranslatedStatus(elements.shareListStatus, reset ? "share.loading" : "share.loadingOlder");
    try {
      const params = new URLSearchParams();
      if (!reset && state.shareBeforeID) {
        params.set("before_id", state.shareBeforeID);
      }
      params.set("limit", String(pageSize));
      const payload = await api("/resources/" + encodeURIComponent(resource.id) + "/shares?" + params.toString());
      if (!state.selectedResource || state.selectedResource.id !== resource.id) {
        return;
      }
      const shares = shareCollection(payload).map(normalizeShare).filter(Boolean);
      if (reset) {
        state.shares = shares;
      } else {
        const existing = new Set(state.shares.map(function (share) { return share.id; }));
        state.shares = state.shares.concat(shares.filter(function (share) {
          return !existing.has(share.id);
        }));
      }
      const pagination = nextPageState(payload, shares);
      state.shareBeforeID = pagination.beforeID;
      state.sharesHaveMore = pagination.hasMore;
      renderShares();
      setTranslatedStatus(elements.shareListStatus, state.shares.length === 1 ? "share.countOne" : "share.countOther", { count: state.shares.length });
    } catch (error) {
      reportError(error, elements.shareListStatus);
    } finally {
      button.disabled = false;
    }
  }

  function localDateTimeMinimum() {
    const date = new Date(Date.now() + 60000);
    const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
    return local.toISOString().slice(0, 16);
  }

  function openShareDialog(resource) {
    state.selectedResource = resource;
    clearTransientShare();
    elements.shareDialogTitle.textContent = translate("share.title");
    elements.shareResourceName.textContent = textValue(resource.name, translate("resources.untitled")) + " / " + resource.id;
    elements.shareExpiry.value = "";
    elements.shareExpiry.min = localDateTimeMinimum();
    elements.shareList.replaceChildren();
    state.shares = [];
    state.shareBeforeID = "";
    state.sharesHaveMore = false;
    setStatus(elements.shareListStatus, "");
    if (typeof elements.shareDialog.showModal === "function") {
      elements.shareDialog.showModal();
    } else {
      elements.shareDialog.setAttribute("open", "");
    }
    loadShares(true);
  }

  function oneTimeURL(payload) {
    if (!payload || typeof payload !== "object") {
      return "";
    }
    const nested = payload.share && typeof payload.share === "object" ? payload.share : {};
    return textValue(payload.url || payload.share_url || payload.one_time_url || nested.url || nested.share_url, "");
  }

  async function revokeShare(share, button) {
    if (!window.confirm(translate("share.revokeConfirm", { id: share.id }))) {
      return;
    }
    button.disabled = true;
    setTranslatedStatus(elements.shareListStatus, "share.revoking");
    try {
      await api("/shares/" + encodeURIComponent(share.id), { method: "DELETE" });
      setTranslatedStatus(elements.shareListStatus, "share.revokedSuccess", null, "success");
      await loadShares(true);
    } catch (error) {
      reportError(error, elements.shareListStatus);
      button.disabled = false;
    }
  }

  async function copyText(value) {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
      await navigator.clipboard.writeText(value);
      return;
    }
    const proxy = document.createElement("textarea");
    proxy.className = "clipboard-proxy";
    proxy.value = value;
    proxy.setAttribute("readonly", "");
    document.body.appendChild(proxy);
    proxy.select();
    const copied = document.execCommand("copy");
    proxy.remove();
    if (!copied) {
      throw new LocalizedError("error.clipboardDenied");
    }
  }

  elements.setupForm.addEventListener("submit", async function (event) {
    event.preventDefault();
    if (elements.setupPassword.value !== elements.setupPasswordConfirm.value) {
      setTranslatedStatus(elements.setupStatus, "setup.passwordMismatch", null, "error");
      elements.setupPasswordConfirm.focus();
      return;
    }
    if (!/^[A-Za-z0-9_-]{43}$/.test(elements.setupToken.value)) {
      setTranslatedStatus(elements.setupStatus, "setup.invalidToken", null, "error");
      elements.setupToken.focus();
      return;
    }
    elements.setupButton.disabled = true;
    elements.setupButton.textContent = translate("setup.creatingButton");
    setTranslatedStatus(elements.setupStatus, "setup.initializing");
    try {
      await api("/bootstrap", {
        method: "POST",
        csrf: false,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          username: elements.setupUsername.value,
          password: elements.setupPassword.value,
          bootstrap_secret: elements.setupToken.value
        })
      });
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
      }
    } finally {
      elements.setupButton.disabled = false;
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

  elements.loginForm.addEventListener("submit", async function (event) {
    event.preventDefault();
    elements.loginButton.disabled = true;
    elements.loginButton.textContent = translate("login.signingInButton");
    setTranslatedStatus(elements.loginStatus, "login.starting");
    try {
      await api("/auth/login/begin", { method: "POST", csrf: false });
      const payload = await api("/auth/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          username: elements.username.value,
          password: elements.password.value
        })
      });
      elements.password.value = "";
      showApp(extractUser(payload));
      await Promise.all([loadResources(true), loadHTTPListenerControl()]);
    } catch (error) {
      elements.password.value = "";
      reportError(error, elements.loginStatus);
    } finally {
      elements.loginButton.disabled = false;
      elements.loginButton.textContent = translate("login.button");
    }
  });

  elements.logoutButton.addEventListener("click", async function () {
    elements.logoutButton.disabled = true;
    try {
      await api("/auth/logout", { method: "POST" });
      showLogin("");
      elements.username.focus();
    } catch (error) {
      if (error instanceof APIError && error.status === 401) {
        showLogin("", "error", "login.sessionEnded");
      } else {
        reportError(error, elements.resourceStatus);
      }
    } finally {
      elements.logoutButton.disabled = false;
    }
  });

  elements.fileInput.addEventListener("change", function () {
    selectFile(elements.fileInput.files && elements.fileInput.files[0]);
  });

  ["dragenter", "dragover"].forEach(function (name) {
    elements.dropZone.addEventListener(name, function (event) {
      event.preventDefault();
      elements.dropZone.classList.add("drag-active");
    });
  });

  ["dragleave", "drop"].forEach(function (name) {
    elements.dropZone.addEventListener(name, function (event) {
      event.preventDefault();
      elements.dropZone.classList.remove("drag-active");
    });
  });

  elements.dropZone.addEventListener("drop", function (event) {
    const files = event.dataTransfer && event.dataTransfer.files;
    selectFile(files && files[0]);
  });

  elements.uploadForm.addEventListener("submit", async function (event) {
    event.preventDefault();
    const file = state.selectedFile;
    if (!file) {
      setTranslatedStatus(elements.uploadStatus, "upload.chooseFirst", null, "error");
      return;
    }
    elements.uploadButton.disabled = true;
    elements.uploadButton.textContent = translate("upload.uploadingButton");
    setTranslatedStatus(elements.uploadStatus, "upload.uploading", { name: file.name });
    try {
      const form = new FormData();
      form.append("file", file, file.name);
      const payload = await api("/intakes", {
        method: "POST",
        headers: { "X-File-Size": String(file.size) },
        body: form
      });
      const resourceID = payload && (payload.resource_id || (payload.resource && payload.resource.id) || payload.id);
      resetSelectedFile();
      setTranslatedStatus(elements.uploadStatus, resourceID ? "upload.completeWithID" : "upload.complete", { id: resourceID }, "success");
      await loadResources(true);
    } catch (error) {
      reportError(error, elements.uploadStatus);
    } finally {
      elements.uploadButton.disabled = false;
      elements.uploadButton.textContent = translate("upload.button");
    }
  });

  elements.refreshButton.addEventListener("click", function () {
    loadResources(true);
  });

  elements.loadMoreButton.addEventListener("click", function () {
    loadResources(false);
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
      const payload = await api("/admin/listeners/http", {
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

  elements.closeShareButton.addEventListener("click", closeShareDialog);
  elements.shareDialog.addEventListener("close", function () {
    clearTransientShare();
    state.selectedResource = null;
  });

  elements.refreshSharesButton.addEventListener("click", function () {
    loadShares(true);
  });

  elements.loadMoreSharesButton.addEventListener("click", function () {
    loadShares(false);
  });

  elements.shareForm.addEventListener("submit", async function (event) {
    event.preventDefault();
    const resource = state.selectedResource;
    if (!resource) {
      return;
    }
    const body = {};
    if (elements.shareExpiry.value) {
      const expiry = new Date(elements.shareExpiry.value);
      if (Number.isNaN(expiry.getTime()) || expiry.getTime() <= Date.now()) {
        setTranslatedStatus(elements.shareCreateStatus, "share.expiryInvalid", null, "error");
        return;
      }
      body.expires_at = expiry.toISOString();
    }

    elements.createShareButton.disabled = true;
    clearTransientShare();
    setTranslatedStatus(elements.shareCreateStatus, "share.creating");
    try {
      const payload = await api("/resources/" + encodeURIComponent(resource.id) + "/shares", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body)
      });
      const url = oneTimeURL(payload);
      elements.shareExpiry.value = "";
      if (url) {
        state.oneTimeURL = url;
        elements.oneTimeURL.textContent = url;
        elements.oneTimeShare.hidden = false;
        setTranslatedStatus(elements.shareCreateStatus, "share.created", null, "success");
      } else {
        setTranslatedStatus(elements.shareCreateStatus, "share.missingURL", null, "error");
      }
      await loadShares(true);
    } catch (error) {
      reportError(error, elements.shareCreateStatus);
    } finally {
      elements.createShareButton.disabled = false;
    }
  });

  elements.copyShareButton.addEventListener("click", async function () {
    if (!state.oneTimeURL) {
      return;
    }
    elements.copyShareButton.disabled = true;
    state.copyButtonState = "copying";
    elements.copyShareButton.textContent = translate("share.copyingButton");
    try {
      await copyText(state.oneTimeURL);
      state.copyButtonState = "copied";
      elements.copyShareButton.textContent = translate("share.copiedButton");
      setTranslatedStatus(elements.shareCreateStatus, "share.copySuccess", null, "success");
    } catch (error) {
      state.copyButtonState = "idle";
      elements.copyShareButton.textContent = translate("share.copyURL");
      elements.copyShareButton.disabled = false;
      reportError(error, elements.shareCreateStatus);
      return;
    }
    window.setTimeout(function () {
      state.copyButtonState = "idle";
      elements.copyShareButton.textContent = translate("share.copyURL");
      elements.copyShareButton.disabled = false;
    }, 1400);
  });

  async function initialize() {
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
      await Promise.all([loadResources(true), loadHTTPListenerControl()]);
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
}());
