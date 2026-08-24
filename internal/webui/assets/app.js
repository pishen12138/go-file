(function () {
  "use strict";

  const csrfCookieName = location.protocol === "http:" ? "gfs_insecure_http_csrf" : "__Host-gfs_csrf";
  const pageSize = 20;
  const enableHTTPConfirmation = "ENABLE_CLEARTEXT_HTTP_EXPOSURE_V1";
  const disableHTTPConfirmation = "DISABLE_HTTP_AND_CONTINUE_VIA_HTTPS_V1";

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
    httpListenerStatus: document.getElementById("http-listener-status")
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
    httpListener: null
  };

  if (location.protocol === "http:") {
    elements.insecureTransportWarning.hidden = false;
  }

  class APIError extends Error {
    constructor(status, code, message) {
      super(message);
      this.name = "APIError";
      this.status = status;
      this.code = code;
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

  function setStatus(node, message, tone) {
    node.textContent = message || "";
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
        throw new Error("The CSRF cookie is missing. Refresh the page and sign in again.");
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
      throw new APIError(response.status, responseErrorCode(payload), responseErrorMessage(payload, response.status));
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
      return { username: "Account" };
    }
    return {
      username: textValue(user.username || user.display_name || user.name, "Account"),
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
    elements.httpListenerBadge.textContent = "Unavailable";
    delete elements.httpListenerBadge.dataset.state;
    elements.httpListenerDesired.textContent = "Unknown";
    elements.httpListenerEffective.textContent = "Unknown";
    elements.httpListenerVersion.textContent = "Unknown";
    elements.httpListenerUpdated.textContent = "Unknown";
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
    elements.oneTimeURL.textContent = "";
    elements.oneTimeShare.hidden = true;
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
    setStatus(elements.setupStatus, "Enter the administrator details and one-time setup token.");
  }

  function showLogin(message, tone) {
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
    setStatus(elements.loginStatus, message || "Sign in to continue.", tone || (message ? "error" : ""));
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
      showLogin("Your session ended. Sign in again.");
      return;
    }
    const message = error && error.message ? error.message : "The request could not be completed.";
    setStatus(node, message, "error");
  }

  function formatBytes(value) {
    const bytes = Number(value);
    if (!Number.isFinite(bytes) || bytes < 0) {
      return "Size unavailable";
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
    return parsed.toLocaleString([], {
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
      throw new Error("The listener control response was invalid.");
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
    elements.httpListenerDesired.textContent = listener.desiredState;
    elements.httpListenerEffective.textContent = listener.effectiveState;
    elements.httpListenerVersion.textContent = listener.stateVersion;
    elements.httpListenerUpdated.textContent = formatTime(listener.updatedAt, "Unknown");
    elements.httpListenerBadge.textContent = listener.effectiveState === "enabled" ? "HTTP exposed" : "HTTP closed";
    elements.httpListenerBadge.dataset.state = listener.effectiveState;

    const converged = listener.desiredState === listener.effectiveState;
    elements.httpListenerForm.hidden = !converged;
    if (!converged) {
      elements.httpListenerRisk.textContent = "Durable and runtime states differ. Restart the application to reconcile before changing exposure again.";
      setStatus(elements.httpListenerStatus, "Listener state requires an application restart.", "error");
      clearHTTPListenerFields();
      return;
    }

    const enabling = listener.desiredState === "disabled";
    const phrase = enabling ? enableHTTPConfirmation : disableHTTPConfirmation;
    elements.httpListenerPhrase.textContent = phrase;
    elements.httpListenerConfirmation.value = "";
    elements.httpListenerButton.textContent = enabling ? "Enable cleartext HTTP" : "Disable HTTP listener";
    elements.httpListenerButton.className = "button " + (enabling ? "button-danger" : "button-secondary") + " button-wide";
    elements.httpListenerRisk.textContent = enabling
      ? "Enabling HTTP exposes credentials, sessions, and files to network observers. This control cannot change the configured address or port."
      : "Disabling HTTP drains the cleartext listener. Continue administration through this HTTPS page.";
  }

  async function loadHTTPListenerControl(options) {
    const input = options || {};
    if (!state.authenticated || state.accountRole !== "admin" || location.protocol !== "https:") {
      hideHTTPListenerControl();
      return;
    }
    if (!input.quiet) {
      setStatus(elements.httpListenerStatus, "Checking HTTP exposure...");
    }
    try {
      const payload = await api("/admin/listeners/http");
      renderHTTPListenerControl(normalizeHTTPListener(payload));
      if (!input.preserveStatus) {
        setStatus(elements.httpListenerStatus, "Listener control is available only through HTTPS.");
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

  function makeButton(label, className) {
    const button = makeElement("button", "button " + className, label);
    button.type = "button";
    return button;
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
      name: textValue(raw.original_filename || raw.filename || raw.name, "Untitled file"),
      size: raw.size !== undefined ? raw.size : raw.size_bytes,
      contentType: textValue(raw.content_type || raw.mime_type, "Unknown type"),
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
      emptyItem.appendChild(makeElement("p", "empty-state", "No files yet. Your first upload will appear here."));
      fragment.appendChild(emptyItem);
    } else {
      for (const resource of state.resources) {
        const item = makeElement("li", "resource-row");

        const nameBlock = makeElement("div", "resource-name");
        nameBlock.appendChild(makeElement("strong", "", resource.name));
        nameBlock.appendChild(makeElement("code", "resource-id", "ID / " + resource.id));

        const metadata = makeElement("div", "resource-meta");
        metadata.appendChild(makeElement("span", "", formatBytes(resource.size)));
        metadata.appendChild(makeElement("span", "", resource.contentType));
        metadata.appendChild(makeElement("span", "", formatTime(resource.createdAt, "Date unavailable")));

        const actions = makeElement("div", "resource-actions");
        const download = makeElement("a", "button button-secondary", "Download");
        download.href = "/resources/" + encodeURIComponent(resource.id) + "/download";
        download.setAttribute("download", resource.name);

        const shares = makeButton("Shares", "button-secondary");
        shares.addEventListener("click", function () {
          openShareDialog(resource);
        });

        const remove = makeButton("Delete", "button-danger");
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
    setStatus(elements.resourceStatus, reset ? "Refreshing files..." : "Loading older files...");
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
      setStatus(elements.resourceStatus, state.resources.length + (state.resources.length === 1 ? " resource" : " resources"));
    } catch (error) {
      reportError(error, elements.resourceStatus);
    } finally {
      button.disabled = false;
    }
  }

  async function deleteResource(resource, button) {
    if (!window.confirm("Permanently delete \"" + resource.name + "\" and its shares?")) {
      return;
    }
    button.disabled = true;
    setStatus(elements.resourceStatus, "Deleting " + resource.name + "...");
    try {
      await api("/resources/" + encodeURIComponent(resource.id), { method: "DELETE" });
      state.resources = state.resources.filter(function (candidate) {
        return candidate.id !== resource.id;
      });
      renderResources();
      setStatus(elements.resourceStatus, "Resource deleted.", "success");
    } catch (error) {
      reportError(error, elements.resourceStatus);
      button.disabled = false;
    }
  }

  function resetSelectedFile() {
    state.selectedFile = null;
    elements.fileInput.value = "";
    elements.fileSummary.textContent = "No file selected";
  }

  function selectFile(file) {
    state.selectedFile = file || null;
    if (!file) {
      elements.fileSummary.textContent = "No file selected";
      return;
    }
    elements.fileSummary.textContent = file.name + " / " + formatBytes(file.size);
    setStatus(elements.uploadStatus, "Ready to upload.");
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
      emptyItem.appendChild(makeElement("p", "empty-state", "No shares have been issued for this resource."));
      fragment.appendChild(emptyItem);
    } else {
      for (const share of state.shares) {
        const item = makeElement("li", "share-row");
        item.appendChild(makeElement("strong", "", "Share #" + share.id));
        const timeline = makeElement("span", "", "Created " + formatTime(share.createdAt, "at an unknown time") + " / Expires " + formatTime(share.expiresAt, "never"));
        item.appendChild(timeline);

        if (share.revoked) {
          item.appendChild(makeElement("span", "share-state revoked", "Revoked"));
        } else {
          const revoke = makeButton("Revoke", "button-danger");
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
    setStatus(elements.shareListStatus, reset ? "Loading shares..." : "Loading older shares...");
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
      setStatus(elements.shareListStatus, state.shares.length + (state.shares.length === 1 ? " issued share" : " issued shares"));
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
    elements.shareDialogTitle.textContent = "Resource shares";
    elements.shareResourceName.textContent = resource.name + " / " + resource.id;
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
    if (!window.confirm("Revoke share #" + share.id + " now?")) {
      return;
    }
    button.disabled = true;
    setStatus(elements.shareListStatus, "Revoking share...");
    try {
      await api("/shares/" + encodeURIComponent(share.id), { method: "DELETE" });
      setStatus(elements.shareListStatus, "Share revoked.", "success");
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
      throw new Error("Clipboard access was denied.");
    }
  }

  elements.setupForm.addEventListener("submit", async function (event) {
    event.preventDefault();
    if (elements.setupPassword.value !== elements.setupPasswordConfirm.value) {
      setStatus(elements.setupStatus, "Passwords do not match.", "error");
      elements.setupPasswordConfirm.focus();
      return;
    }
    if (!/^[A-Za-z0-9_-]{43}$/.test(elements.setupToken.value)) {
      setStatus(elements.setupStatus, "The setup token must be 43 unpadded base64url characters.", "error");
      elements.setupToken.focus();
      return;
    }
    elements.setupButton.disabled = true;
    elements.setupButton.textContent = "Creating administrator...";
    setStatus(elements.setupStatus, "Initializing administrator access...");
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
      showLogin("Setup complete. Sign in with the administrator account.", "success");
      elements.username.focus();
    } catch (error) {
      if (error instanceof APIError && error.status === 409) {
        clearSetupFields();
        showLogin("Setup is already complete. Sign in to continue.");
        elements.username.focus();
      } else {
        reportError(error, elements.setupStatus);
      }
    } finally {
      elements.setupButton.disabled = false;
      elements.setupButton.textContent = "Create administrator";
    }
  });

  elements.loginForm.addEventListener("submit", async function (event) {
    event.preventDefault();
    elements.loginButton.disabled = true;
    elements.loginButton.textContent = "Signing in...";
    setStatus(elements.loginStatus, "Starting secure sign-in...");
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
      elements.loginButton.textContent = "Sign in";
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
        showLogin("Your session ended. Sign in again.");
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
      setStatus(elements.uploadStatus, "Choose a file before uploading.", "error");
      return;
    }
    elements.uploadButton.disabled = true;
    elements.uploadButton.textContent = "Uploading...";
    setStatus(elements.uploadStatus, "Uploading " + file.name + "...");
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
      setStatus(elements.uploadStatus, resourceID ? "Upload complete. Resource " + resourceID + " created." : "Upload complete.", "success");
      await loadResources(true);
    } catch (error) {
      reportError(error, elements.uploadStatus);
    } finally {
      elements.uploadButton.disabled = false;
      elements.uploadButton.textContent = "Upload file";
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
      setStatus(elements.httpListenerStatus, "Refresh or restart before changing HTTP exposure.", "error");
      return;
    }
    const desiredState = listener.desiredState === "disabled" ? "enabled" : "disabled";
    const riskConfirmation = desiredState === "enabled" ? enableHTTPConfirmation : disableHTTPConfirmation;
    if (elements.httpListenerConfirmation.value !== riskConfirmation) {
      elements.httpListenerPassword.value = "";
      setStatus(elements.httpListenerStatus, "Type the complete risk confirmation exactly as shown.", "error");
      elements.httpListenerConfirmation.focus();
      return;
    }
    if (!elements.httpListenerPassword.value) {
      setStatus(elements.httpListenerStatus, "Enter your current administrator password.", "error");
      elements.httpListenerPassword.focus();
      return;
    }

    elements.httpListenerButton.disabled = true;
    elements.httpListenerForm.setAttribute("aria-busy", "true");
    setStatus(elements.httpListenerStatus, desiredState === "enabled" ? "Preparing cleartext HTTP exposure..." : "Draining the HTTP listener...");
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
        setStatus(elements.httpListenerStatus, desiredState === "enabled" ? "Cleartext HTTP is enabled." : "HTTP is disabled. Continue through HTTPS.", "success");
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
        setStatus(elements.shareCreateStatus, "Choose a future expiry or leave it blank.", "error");
        return;
      }
      body.expires_at = expiry.toISOString();
    }

    elements.createShareButton.disabled = true;
    clearTransientShare();
    setStatus(elements.shareCreateStatus, "Creating share...");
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
        setStatus(elements.shareCreateStatus, "Share created. Copy its URL before closing this panel.", "success");
      } else {
        setStatus(elements.shareCreateStatus, "Share created, but no one-time URL was returned.", "error");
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
    try {
      await copyText(state.oneTimeURL);
      elements.copyShareButton.textContent = "Copied";
      setStatus(elements.shareCreateStatus, "URL copied. It will not appear in the share list.", "success");
    } catch (error) {
      reportError(error, elements.shareCreateStatus);
    } finally {
      window.setTimeout(function () {
        elements.copyShareButton.textContent = "Copy URL";
        elements.copyShareButton.disabled = false;
      }, 1400);
    }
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
        showLogin("Web setup is unavailable. Ask the operator to enable the one-time setup token.");
        return;
      }
      const payload = await api("/auth/session");
      showApp(extractUser(payload));
      await Promise.all([loadResources(true), loadHTTPListenerControl()]);
    } catch (error) {
      if (error instanceof APIError && error.status === 401) {
        showLogin("");
      } else {
        showLogin("Installation or session status could not be verified.");
      }
    }
  }

  initialize();
}());
