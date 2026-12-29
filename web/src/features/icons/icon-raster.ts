import type { IconState } from "../../lib/api";

export const ICON_RASTER_JOBS = [
  { file: "tab-32.png", variant: "tab", size: 32 },
  { file: "app-180.png", variant: "app", size: 180 },
  { file: "app-192.png", variant: "app", size: 192 },
  { file: "app-512.png", variant: "app", size: 512 },
  { file: "maskable-192.png", variant: "maskable", size: 192 },
  { file: "maskable-512.png", variant: "maskable", size: 512 },
] as const;

type RasterJob = (typeof ICON_RASTER_JOBS)[number];
type RasterVariant = RasterJob["variant"];
type IconRasterSource = Pick<IconState, "version" | "rasters">;

export type IconRasterRender = (svg: string, size: number) => Blob | Promise<Blob>;

export type IconRasterOptions = {
  fetchImpl?: typeof fetch;
  render?: IconRasterRender;
  signal?: AbortSignal;
};

async function renderIconRaster(svg: string, size: number): Promise<Blob> {
  const image = new Image();
  image.decoding = "async";
  await new Promise<void>((resolve, reject) => {
    image.onload = () => resolve();
    image.onerror = () => reject(new Error("图标栅格化失败"));
    image.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
  });
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  const context = canvas.getContext("2d");
  if (!context) throw new Error("图标栅格化失败");
  context.drawImage(image, 0, 0, size, size);
  const blob = await new Promise<Blob | null>((resolve) => {
    canvas.toBlob(resolve, "image/png");
  });
  if (!blob) throw new Error("图标栅格化失败");
  return blob;
}

export async function ensureIconRasters(
  icon: IconRasterSource,
  options: IconRasterOptions = {},
): Promise<boolean> {
  const { fetchImpl = fetch, render = renderIconRaster, signal } = options;
  const present = new Set(icon.rasters);
  const groups = new Map<RasterVariant, RasterJob[]>();
  for (const job of ICON_RASTER_JOBS) {
    if (present.has(job.file)) continue;
    const jobs = groups.get(job.variant);
    if (jobs) jobs.push(job);
    else groups.set(job.variant, [job]);
  }
  if (groups.size === 0) return true;
  try {
    for (const [variant, jobs] of groups) {
      if (signal?.aborted) return false;
      const svgResponse = await fetchImpl(`/icons/${icon.version}/${variant}.svg`, { signal });
      if (!svgResponse.ok) return false;
      const svg = await svgResponse.text();
      for (const job of jobs) {
        if (signal?.aborted) return false;
        const blob = await render(svg, job.size);
        if (signal?.aborted) return false;
        const uploadResponse = await fetchImpl(`/api/icon/${icon.version}/${job.file}`, {
          method: "PUT",
          headers: { "Content-Type": "image/png" },
          body: blob,
          signal,
        });
        if (!uploadResponse.ok) return false;
      }
    }
  } catch {
    return false;
  }
  return true;
}
