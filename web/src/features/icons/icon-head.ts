import type { IconState } from "../../lib/api";

const ICON_ATTRIBUTE = "data-mino-icon";

function appendIconLink(head: HTMLElement, attributes: Record<string, string>): void {
  const link = document.createElement("link");
  for (const [name, value] of Object.entries(attributes)) link.setAttribute(name, value);
  link.setAttribute(ICON_ATTRIBUTE, "");
  head.appendChild(link);
}

export function setIconHead(icon: IconState): void {
  const head = document.head;
  head.querySelectorAll(`link[${ICON_ATTRIBUTE}]`).forEach((node) => node.remove());
  const href = (file: string) => `/icons/${icon.version}/${file}`;
  const rasters = new Set(icon.rasters);
  appendIconLink(head, {
    rel: "icon",
    type: "image/svg+xml",
    href: href("tab.svg"),
  });
  if (rasters.has("tab-32.png")) {
    appendIconLink(head, {
      rel: "icon",
      type: "image/png",
      sizes: "32x32",
      href: href("tab-32.png"),
    });
  }
  if (rasters.has("app-180.png")) {
    appendIconLink(head, {
      rel: "apple-touch-icon",
      sizes: "180x180",
      href: href("app-180.png"),
    });
  }
  appendIconLink(head, {
    rel: "manifest",
    href: icon.manifestHref,
  });
}
