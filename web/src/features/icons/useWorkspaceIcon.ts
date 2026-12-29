import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  fetchIconCatalog,
  fetchIconState,
  type IconCatalog,
  type IconState,
} from "../../lib/api";
import { setIconHead } from "./icon-head";
import { ICON_RASTER_JOBS, ensureIconRasters } from "./icon-raster";

export type IconSettingsData = {
  current: IconState | null;
  catalog: IconCatalog | null;
  error: string | null;
  onRetry: () => void;
};

function iconErrorMessage(error: unknown): string {
  return error instanceof Error && error.message ? error.message : "无法读取图标设置";
}

function hasMissingRasters(icon: IconState): boolean {
  const present = new Set(icon.rasters);
  return ICON_RASTER_JOBS.some((job) => !present.has(job.file));
}

function sameIconState(a: IconState, b: IconState): boolean {
  return (
    a.version === b.version &&
    a.mode === b.mode &&
    a.color === b.color &&
    a.mark.kind === b.mark.kind &&
    a.mark.value === b.mark.value &&
    a.manifestHref === b.manifestHref &&
    a.rasters.length === b.rasters.length &&
    a.rasters.every((file, index) => file === b.rasters[index])
  );
}

export function useWorkspaceIcon(): { data: IconSettingsData; refresh: () => Promise<void> } {
  const [current, setCurrent] = useState<IconState | null>(null);
  const [catalog, setCatalog] = useState<IconCatalog | null>(null);
  const [error, setError] = useState<string | null>(null);
  const requestSequence = useRef(0);
  const requestAbort = useRef<AbortController | null>(null);

  const loadAll = useCallback(async () => {
    requestAbort.current?.abort();
    const controller = new AbortController();
    requestAbort.current = controller;
    const request = ++requestSequence.current;
    try {
      const [state, options] = await Promise.all([
        fetchIconState(controller.signal),
        fetchIconCatalog(controller.signal),
      ]);
      if (controller.signal.aborted || request !== requestSequence.current) return;
      setCurrent(state);
      setCatalog(options);
      setError(null);
    } catch (cause) {
      if (controller.signal.aborted || request !== requestSequence.current) return;
      setError(iconErrorMessage(cause));
    }
  }, []);

  const refresh = useCallback(async () => {
    requestAbort.current?.abort();
    const controller = new AbortController();
    requestAbort.current = controller;
    const request = ++requestSequence.current;
    try {
      const state = await fetchIconState(controller.signal);
      if (controller.signal.aborted || request !== requestSequence.current) return;
      setCurrent(state);
      setError(null);
    } catch (cause) {
      if (controller.signal.aborted || request !== requestSequence.current) return;
      setError(iconErrorMessage(cause));
    }
  }, []);

  const onRetry = useCallback(() => {
    void loadAll();
  }, [loadAll]);

  useEffect(() => {
    void loadAll();
    return () => {
      requestAbort.current?.abort();
    };
  }, [loadAll]);

  useEffect(() => {
    if (!current) return;
    setIconHead(current);
    if (!hasMissingRasters(current)) return;
    const controller = new AbortController();
    void (async () => {
      try {
        await ensureIconRasters(current, { signal: controller.signal });
      } catch {
        /* a failed or rejected raster result is resolved by re-reading /api/icon below */
      }
      if (controller.signal.aborted) return;
      try {
        const next = await fetchIconState(controller.signal);
        if (controller.signal.aborted || sameIconState(next, current)) return;
        setCurrent(next);
      } catch {
        /* raster preparation failures must not surface as icon settings errors */
      }
    })();
    return () => {
      controller.abort();
    };
  }, [current]);

  const data = useMemo(
    () => ({ current, catalog, error, onRetry }),
    [current, catalog, error, onRetry],
  );
  return { data, refresh };
}
