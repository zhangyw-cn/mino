export type MermaidRenderer = {
  renderFence(code: HTMLElement, gen: number, currentGen: () => number): Promise<void>;
};

export function observeMermaidFences(options: {
  container: HTMLElement;
  gen: number;
  currentGen: () => number;
  loadRenderer: () => Promise<MermaidRenderer>;
}): () => void {
  const codes = Array.from(
    options.container.querySelectorAll("pre code.language-mermaid"),
  ) as HTMLElement[];
  if (codes.length === 0) return () => {};

  let closed = false;
  let rendering = false;
  let rendererPromise: Promise<MermaidRenderer> | null = null;
  const queue: HTMLElement[] = [];
  const seen = new Set<HTMLElement>();
  const alive = () => !closed && options.gen === options.currentGen();

  async function pump(): Promise<void> {
    if (rendering || !alive()) return;
    rendering = true;
    try {
      while (queue.length > 0 && alive()) {
        let renderer: MermaidRenderer;
        try {
          rendererPromise ??= options.loadRenderer();
          renderer = await rendererPromise;
        } catch {
          queue.length = 0;
          return;
        }
        if (!alive()) return;
        const code = queue.shift();
        if (!code?.isConnected) continue;
        try {
          await renderer.renderFence(code, options.gen, options.currentGen);
        } catch {
          /* leave that fence as source */
        }
      }
    } finally {
      rendering = false;
      if (alive() && queue.length > 0) void pump();
    }
  }

  function enqueue(code: HTMLElement) {
    if (!alive() || seen.has(code) || !code.isConnected) return;
    seen.add(code);
    queue.push(code);
    queue.sort((a, b) => {
      if (a === b) return 0;
      const pos = a.compareDocumentPosition(b);
      if (pos & Node.DOCUMENT_POSITION_FOLLOWING) return -1;
      if (pos & Node.DOCUMENT_POSITION_PRECEDING) return 1;
      return 0;
    });
    observer.unobserve(code);
    void pump();
  }

  const observer = new IntersectionObserver(
    (entries) => {
      if (!alive()) return;
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        if (entry.target instanceof HTMLElement) enqueue(entry.target);
      }
    },
    { root: null, rootMargin: "400px", threshold: 0 },
  );

  for (const code of codes) observer.observe(code);

  return () => {
    closed = true;
    observer.disconnect();
  };
}
