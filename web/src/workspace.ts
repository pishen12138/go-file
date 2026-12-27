import { ref } from "vue";

export const panels = ["library", "upload", "shares", "recycle", "usage", "token", "admin", "catalog"] as const;
export type Panel = typeof panels[number];
export const panel = ref<Panel>("library");
export const administrator = ref(false);
export const transfers = ref(0);

// Keep mounted panels alive: changing views must not reset a queue or a mutation lock.
export function navigatePanel(next: Panel, focus = true) {
  if (next === "admin" && !administrator.value) return;
  panel.value = next;
  for (const name of panels) document.getElementById(`${name}-app`)!.hidden = name !== next;
  if (focus) {
    document.getElementById("workspace")?.focus({ preventScroll: true });
    window.scrollTo(0, 0);
  }
}
