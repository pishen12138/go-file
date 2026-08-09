(function () {
  "use strict";

  const csrfCookieName = "__Host-gfs_csrf";
  const pageSize = 20;

  const elements = {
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
    refreshSharesButton: document.getElementById("refresh-shares-button")
  };

  const state = {
    authenticated: false,
    resources: [],
    beforeID: "",
    hasMore: false,
    selectedFile: null,
    selectedResource: null,
    oneTimeURL: ""
  };

  class APIError extends Error {
    constructor(status, message) {
      super(message);
      this.name = "APIError";
      this.status = status;
    }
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
      throw new APIError(response.status, responseErrorMessage(payload, response.status));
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
      username: textValue(user.username || user.display_name || user.name, "Account")
    };
  }

  function closeShareDialog() {
    if (elements.shareDialog.open && typeof elements.shareDialog.close === "function") {
      elements.shareDialog.close();
    } else {
      elements.shareDialog.removeAttribute("open");
    }
    clearTransientShare();
    state.selectedResource = null;
  }

  function clearTransientShare() {
    state.oneTimeURL = "";
    elements.oneTimeURL.textContent = "";
    elements.oneTimeShare.hidden = true;
    setStatus(elements.shareCreateStatus, "");
  }

  function showLogin(message) {
    state.authenticated = false;
    state.resources = [];
    state.beforeID = "";
    state.hasMore = false;
    state.selectedFile = null;
    elements.appView.hidden = true;
    elements.loginView.hidden = false;
    elements.password.value = "";
    elements.resourceList.replaceChildren();
    resetSelectedFile();
    if (elements.shareDialog.open) {
      closeShareDialog();
    }
    setStatus(elements.loginStatus, message || "Sign in to continue.", message ? "error" : "");
  }

  function showApp(user) {
    state.authenticated = true;
    elements.accountName.textContent = user.username;
    elements.loginView.hidden = true;
    elements.appView.hidden = false;
    setStatus(elements.loginStatus, "");
  }

  function reportError(error, node) {
    if (error instanceof APIError && error.status === 401 && state.authenticated) {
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

  function renderShares(shares) {
    const fragment = document.createDocumentFragment();
    if (!shares.length) {
      const emptyItem = makeElement("li");
      emptyItem.appendChild(makeElement("p", "empty-state", "No shares have been issued for this resource."));
      fragment.appendChild(emptyItem);
    } else {
      for (const share of shares) {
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
  }

  async function loadShares() {
    const resource = state.selectedResource;
    if (!resource) {
      return;
    }
    elements.refreshSharesButton.disabled = true;
    setStatus(elements.shareListStatus, "Loading shares...");
    try {
      const payload = await api("/resources/" + encodeURIComponent(resource.id) + "/shares");
      if (!state.selectedResource || state.selectedResource.id !== resource.id) {
        return;
      }
      const shares = shareCollection(payload).map(normalizeShare).filter(Boolean);
      renderShares(shares);
      setStatus(elements.shareListStatus, shares.length + (shares.length === 1 ? " issued share" : " issued shares"));
    } catch (error) {
      reportError(error, elements.shareListStatus);
    } finally {
      elements.refreshSharesButton.disabled = false;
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
    setStatus(elements.shareListStatus, "");
    if (typeof elements.shareDialog.showModal === "function") {
      elements.shareDialog.showModal();
    } else {
      elements.shareDialog.setAttribute("open", "");
    }
    loadShares();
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
      await loadShares();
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
      await loadResources(true);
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

  elements.closeShareButton.addEventListener("click", closeShareDialog);
  elements.shareDialog.addEventListener("close", function () {
    clearTransientShare();
    state.selectedResource = null;
  });

  elements.refreshSharesButton.addEventListener("click", loadShares);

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
      await loadShares();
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
      const payload = await api("/auth/session");
      showApp(extractUser(payload));
      await loadResources(true);
    } catch (error) {
      if (error instanceof APIError && error.status === 401) {
        showLogin("");
      } else {
        showLogin("Session check failed. You can still try to sign in.");
      }
    }
  }

  initialize();
}());
