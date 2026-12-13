export async function copyText(value: string, container: HTMLElement = document.body): Promise<boolean> {
  if (navigator.clipboard) {
    try { await navigator.clipboard.writeText(value); return true; } catch { /* Use the browser fallback. */ }
  }
  const previous = document.activeElement;
  const field = document.createElement("textarea");
  field.value = value;
  field.readOnly = true;
  field.className = "copy-field";
  // A modal dialog makes everything outside it inert, including selection targets.
  container.appendChild(field);
  try {
    field.focus({ preventScroll: true });
    if (document.activeElement !== field) return false;
    field.select();
    return document.execCommand("copy");
  } catch { return false; } finally {
    field.remove();
    if (previous instanceof HTMLElement && previous.isConnected) previous.focus({ preventScroll: true });
  }
}

export function imageLinkSet(url: string, name: string): { url: string; markdown: string; html: string; bbcode: string } {
  const escaped = name.replaceAll("\\", "\\\\").replaceAll("[", "\\[").replaceAll("]", "\\]");
  const htmlURL = url.replaceAll("&", "&amp;").replaceAll('"', "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
  const htmlName = name.replaceAll("&", "&amp;").replaceAll('"', "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
  return { url, markdown: `![${escaped}](${url})`, html: `<img src="${htmlURL}" alt="${htmlName}">`, bbcode: `[img]${url}[/img]` };
}
