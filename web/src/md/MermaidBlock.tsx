import mermaid from "mermaid";
import { createMermaidBlock, type MermaidBlockInstance } from "../lib/mermaid-block";

let mermaidInitialized = false;
let mermaidRunChain: Promise<unknown> = Promise.resolve();

function runMermaid(node: HTMLElement): Promise<void> {
  const run = mermaidRunChain.then(() => mermaid.run({ nodes: [node] }));
  mermaidRunChain = run.then(
    () => undefined,
    () => undefined,
  );
  return run.then(() => undefined);
}

function ensureMermaidInit() {
  if (mermaidInitialized) return;
  mermaid.initialize({ startOnLoad: false, theme: "dark", securityLevel: "strict" });
  mermaidInitialized = true;
}

/** Replace ```mermaid fences in rendered markdown with interactive blocks. */
export async function replaceMermaidBlocksIn(
  container: HTMLElement,
  gen: number,
  currentGen: () => number,
): Promise<void> {
  const blocks = container.querySelectorAll("pre code.language-mermaid");
  if (!blocks.length) return;
  if (gen !== currentGen()) return;
  ensureMermaidInit();
  const instances: MermaidBlockInstance[] = [];
  for (const block of blocks) {
    const pre = block.parentElement;
    if (!pre) continue;
    const inst = createMermaidBlock(block.textContent || "");
    pre.replaceWith(inst.root);
    instances.push(inst);
  }
  for (const inst of instances) {
    if (gen !== currentGen()) return;
    try {
      await runMermaid(inst.diagramEl);
      inst.cacheBaseSize();
    } catch {
      inst.setRenderFailed();
    }
  }
}

export async function renderMermaidFence(
  code: HTMLElement,
  gen: number,
  currentGen: () => number,
): Promise<void> {
  if (gen !== currentGen() || !code.isConnected) return;
  const pre = code.parentElement;
  if (!pre || !code.classList.contains("language-mermaid")) return;
  ensureMermaidInit();
  const inst = createMermaidBlock(code.textContent || "");
  if (gen !== currentGen() || !code.isConnected) return;
  pre.replaceWith(inst.root);
  try {
    await runMermaid(inst.diagramEl);
    if (gen !== currentGen()) return;
    inst.cacheBaseSize();
  } catch {
    if (gen !== currentGen()) return;
    inst.setRenderFailed();
  }
}
