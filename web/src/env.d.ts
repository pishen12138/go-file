/// <reference types="vite/client" />

declare module "*.vue" {
  import type { DefineComponent } from "vue";
  const component: DefineComponent<Record<string, never>, Record<string, never>, unknown>;
  export default component;
}

interface Window {
  gfsAuthAPI: {
    translate(key: string): string;
    status(target: "setup" | "login", key: string, tone?: string): void;
    error(target: "setup" | "login", error: unknown): void;
    uncertain(error: unknown): boolean;
    conflict(error: unknown): boolean;
    setupStatus(): Promise<unknown>;
    bootstrap(username: string, password: string, secret: string): Promise<void>;
    showLogin(key: string, tone: string): void;
    login(username: string, password: string): Promise<void>;
    logout(): Promise<void>;
  };
  gfsLibraryAPI: {
    root(): Promise<unknown>;
    listFolders(parentID: number): Promise<unknown>;
    getFolder(folderID: number): Promise<unknown>;
    createFolder(input: { name: string; parent_id: number }): Promise<unknown>;
    replaceFolder(folderID: number, input: { name: string; parent_id: number }): Promise<unknown>;
    listResources(query: string): Promise<unknown>;
    getResource(resourceID: number): Promise<unknown>;
    replaceResource(resourceID: number, input: { folder_id: number; name: string; title: string; description: string; tag_ids: number[] }): Promise<unknown>;
    patchResource(resourceID: number, input: import("./resources").ResourcePatch): Promise<unknown>;
    recycle(resourceID: number): Promise<unknown>;
    getPublication(resourceID: number): Promise<unknown>;
    publish(resourceID: number): Promise<unknown>;
    unpublish(publicationID: number): Promise<unknown>;
    republish(publicationID: number): Promise<unknown>;
    rotatePublication(publicationID: number): Promise<unknown>;
    listTags(): Promise<unknown>;
    getTag(tagID: number): Promise<unknown>;
    createTag(input: { name: string }): Promise<unknown>;
    replaceTag(tagID: number, input: { name: string }): Promise<unknown>;
    deleteTag(tagID: number): Promise<unknown>;
    downloadURL(resourceID: number): string;
    openShares(resource: import("./resources").Resource): void;
    openFolderShares(folder: import("./resources").Folder): void;
  };
  gfsRecycleAPI: {
    list(cursor: string | null): Promise<unknown>;
    get(resourceID: number): Promise<unknown>;
    restore(resourceID: number): Promise<unknown>;
    purge(resourceID: number): Promise<unknown>;
    refreshActive(resource: import("./resources").Resource): void;
  };
  gfsUploadAPI: {
    upload(file: File, metadata: import("./uploads").UploadMetadata, onProgress: (loaded: number, total: number, computable: boolean) => void, kind?: "text"): {
      promise: Promise<unknown>;
      abort(): void;
    };
    uploadImage(file: File, metadata: import("./uploads").UploadMetadata, publish: boolean, onProgress: (loaded: number, total: number, computable: boolean) => void): {
      promise: Promise<unknown>;
      abort(): void;
    };
    refreshResources(): Promise<void>;
    recheck(resourceID: number): Promise<unknown>;
  };
  gfsTokenAPI: {
    list(beforeID: number | null): Promise<unknown>;
    create(input: { name: string; scopes: string[]; expires_at: string }): Promise<unknown>;
    revoke(tokenID: number): Promise<unknown>;
  };
  gfsShareAPI: {
    policy(): Promise<unknown>;
    list(beforeID: number | null): Promise<unknown>;
    create(input: import("./shares").ShareCreateInput): Promise<unknown>;
    revoke(shareID: number): Promise<unknown>;
  };
  gfsAdminAPI: {
    publicationStats(days: 7 | 30): Promise<unknown>;
    stats(): Promise<unknown>;
    getIndexing(): Promise<unknown>;
    setIndexing(enabled: boolean, expectedVersion: number): Promise<unknown>;
    getGroup(groupID: number): Promise<unknown>;
    listAdminResources(beforeID: number | null): Promise<unknown>;
    getAdminResource(resourceID: number): Promise<unknown>;
    publishResource(resourceID: number): Promise<unknown>;
    mutatePublication(publicationID: number, action: "hide" | "unhide" | "rotate" | "revoke", reason?: string): Promise<unknown>;
    clearPublicationBlock(resourceID: number, publish: boolean): Promise<unknown>;
    listGroups(beforeID: number | null): Promise<unknown>;
    createGroup(input: unknown): Promise<unknown>;
    replaceGroup(groupID: number, input: unknown): Promise<unknown>;
    deleteGroup(groupID: number): Promise<unknown>;
    listUsers(beforeID: number | null): Promise<unknown>;
    createUser(input: { username: string; password: string; group_id: number }): Promise<unknown>;
    setUserStatus(userID: number, status: "active" | "disabled"): Promise<unknown>;
    setUserGroup(userID: number, groupID: number): Promise<unknown>;
    getOverride(userID: number): Promise<unknown>;
    replaceOverride(userID: number, input: unknown): Promise<unknown>;
    clearOverride(userID: number): Promise<unknown>;
  };
}
