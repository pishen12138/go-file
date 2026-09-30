export async function copyText(value: string): Promise<boolean> {
  if (navigator.clipboard) {
    try { await navigator.clipboard.writeText(value); return true; } catch { /* Use the browser fallback. */ }
  }
  const field = document.createElement("textarea");
  field.value = value; field.setAttribute("readonly", ""); field.style.position = "fixed"; field.style.opacity = "0";
  document.body.appendChild(field); field.select();
  try { return document.execCommand("copy"); } catch { return false; } finally { field.remove(); }
}

export function imageLinkSet(url: string, name: string): { url: string; markdown: string; html: string; bbcode: string } {
  const escaped = name.replaceAll("\\", "\\\\").replaceAll("]", "\\]");
  const htmlURL = url.replaceAll("&", "&amp;").replaceAll('"', "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
  const htmlName = name.replaceAll("&", "&amp;").replaceAll('"', "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
  return { url, markdown: `![${escaped}](${url})`, html: `<img src="${htmlURL}" alt="${htmlName}">`, bbcode: `[img]${url}[/img]` };
}
