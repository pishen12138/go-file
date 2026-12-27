import { createApp } from "vue";
import AuthShell from "./AuthShell.vue";
import WorkspaceNav from "./WorkspaceNav.vue";
import PublicCatalog from "./PublicCatalog.vue";
import AdminPanel from "./AdminPanel.vue";
import LibraryPanel from "./LibraryPanel.vue";
import RecyclePanel from "./RecyclePanel.vue";
import ShareDetail from "./ShareDetail.vue";
import SharePanel from "./SharePanel.vue";
import TokenPanel from "./TokenPanel.vue";
import UploadPanel from "./UploadPanel.vue";
import UsagePanel from "./UsagePanel.vue";
import "./admin.css";
import "./public.css";
import "./library.css";
import "./recycle.css";
import "./share.css";
import "./tokens.css";
import "./uploads.css";
import "./usage.css";
import "./workspace.css";

const uploadMount = document.getElementById("upload-app");
createApp(WorkspaceNav).mount("#workspace-nav");
const authMount = document.getElementById("auth-app");
if (authMount) createApp(AuthShell).mount(authMount);
window.dispatchEvent(new Event("gfs:auth-ready"));

if (uploadMount) createApp(UploadPanel).mount(uploadMount);

const libraryMount = document.getElementById("library-app");
if (libraryMount) createApp(LibraryPanel).mount(libraryMount);

const mount = document.getElementById("usage-app");
if (mount) createApp(UsagePanel).mount(mount);

const tokenMount = document.getElementById("token-app");
if (tokenMount) createApp(TokenPanel).mount(tokenMount);

const recycleMount = document.getElementById("recycle-app");
if (recycleMount) createApp(RecyclePanel).mount(recycleMount);

const shareMount = document.getElementById("share-app");
if (shareMount) createApp(SharePanel).mount(shareMount);

const adminMount = document.getElementById("admin-app");
if (adminMount) createApp(AdminPanel).mount(adminMount);

const publicMount = document.getElementById("public-app");
if (publicMount && /^\/s\/gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(location.pathname)) createApp(ShareDetail).mount(publicMount);
else if (publicMount && (location.pathname === "/" || /^\/r\/[A-Za-z0-9_-]{43}$/.test(location.pathname))) createApp(PublicCatalog).mount(publicMount);
