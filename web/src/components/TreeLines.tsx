import { type ReactNode } from "react";

export function TreeLines({
  depth,
  isLast,
  ancestorLastFlags,
  showFolderStub,
}: {
  depth: number;
  isLast: boolean;
  ancestorLastFlags: boolean[];
  showFolderStub: boolean;
}) {
  const segments: ReactNode[] = [];

  for (let i = 0; i < depth - 1; i++) {
    if (!ancestorLastFlags[i]) {
      segments.push(
        <span
          key={`a-${i}`}
          className="absolute inset-y-0 w-px bg-split"
          style={{ left: 16 + i * 16 }}
        />,
      );
    }
  }

  if (depth > 0) {
    const x = 16 + (depth - 1) * 16;
    segments.push(
      <span key="l-v-top" className="absolute w-px bg-split" style={{ left: x, top: 0, height: 11 }} />,
    );
    segments.push(
      <span key="l-h" className="absolute h-px bg-split" style={{ left: x, top: 11, width: 8 }} />,
    );
    if (!isLast) {
      segments.push(
        <span key="l-v-bot" className="absolute w-px bg-split" style={{ left: x, top: 11, bottom: 0 }} />,
      );
    }
  }

  if (showFolderStub) {
    const x = 16 + depth * 16;
    segments.push(
      <span key="stub" className="absolute w-px bg-split" style={{ left: x, top: 19, bottom: 0 }} />,
    );
  }

  if (segments.length === 0) return null;
  return (
    <span className="mino-tree-lines pointer-events-none absolute inset-y-0 left-0" aria-hidden>
      {segments}
    </span>
  );
}
