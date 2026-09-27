import { type ReactNode } from "react";
import { Icon, fileIconName, type IconName } from "../../components/Icon";
import type { TreeNode } from "../../lib/api";

type ExplorerTreeProps = {
  root: TreeNode | null;
  expandedPaths: Set<string>;
  selectedPath: string;
  onToggleExpand: (path: string, expanded: boolean) => void;
  onOpenPath: (path: string) => void;
  statusMessage?: string | null;
};

function TreeLines({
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
          className="absolute inset-y-0 w-px bg-[#373737]"
          style={{ left: 16 + i * 16 }}
        />,
      );
    }
  }

  if (depth > 0) {
    const x = 16 + (depth - 1) * 16;
    segments.push(
      <span
        key="l-v-top"
        className="absolute w-px bg-[#373737]"
        style={{ left: x, top: 0, height: 11 }}
      />,
    );
    segments.push(
      <span
        key="l-h"
        className="absolute h-px bg-[#373737]"
        style={{ left: x, top: 11, width: 8 }}
      />,
    );
    if (!isLast) {
      segments.push(
        <span
          key="l-v-bot"
          className="absolute w-px bg-[#373737]"
          style={{ left: x, top: 11, bottom: 0 }}
        />,
      );
    }
  }

  if (showFolderStub) {
    const x = 16 + depth * 16;
    segments.push(
      <span
        key="stub"
        className="absolute w-px bg-[#373737]"
        style={{ left: x, top: 19, bottom: 0 }}
      />,
    );
  }

  if (segments.length === 0) return null;
  return (
    <span
      data-testid="tree-lines"
      className="pointer-events-none absolute inset-y-0 left-0"
      aria-hidden
    >
      {segments}
    </span>
  );
}

function TreeRow({
  node,
  expandedPaths,
  selectedPath,
  onToggleExpand,
  onOpenPath,
  depth,
  isLast,
  ancestorLastFlags,
}: {
  node: TreeNode;
  expandedPaths: Set<string>;
  selectedPath: string;
  onToggleExpand: (path: string, expanded: boolean) => void;
  onOpenPath: (path: string) => void;
  depth: number;
  isLast: boolean;
  ancestorLastFlags: boolean[];
}) {
  const pad = 8 + depth * 16;

  if (node.type === "file") {
    const selected = node.path === selectedPath;
    return (
      <li>
        <button
          type="button"
          title={node.path}
          className={`mino-list-row relative flex w-full items-center gap-1 py-0.5 pr-2 text-left text-[13px] leading-[22px] ${
            selected ? "mino-selected" : "text-[#cccccc]"
          }`}
          style={{ paddingLeft: pad }}
          onClick={() => onOpenPath(node.path)}
        >
          <TreeLines
            depth={depth}
            isLast={isLast}
            ancestorLastFlags={ancestorLastFlags}
            showFolderStub={false}
          />
          <Icon name={fileIconName(node.path)} size={16} />
          <span className="truncate">{node.name}</span>
        </button>
      </li>
    );
  }

  const expanded = expandedPaths.has(node.path);
  const folderIcon: IconName = expanded ? "folder-open" : "folder";
  const children = node.children ?? [];
  const showFolderStub = expanded && children.length > 0;

  return (
    <li>
      <button
        type="button"
        title={node.path || node.name}
        aria-expanded={expanded}
        className="mino-list-row relative flex w-full items-center gap-1 py-0.5 pr-2 text-left text-[13px] leading-[22px] text-[#cccccc]"
        style={{ paddingLeft: pad }}
        onClick={() => onToggleExpand(node.path, !expanded)}
      >
        <TreeLines
          depth={depth}
          isLast={isLast}
          ancestorLastFlags={ancestorLastFlags}
          showFolderStub={showFolderStub}
        />
        <Icon name={folderIcon} size={16} />
        <span className="truncate">{node.name}</span>
      </button>
      {showFolderStub ? (
        <ul>
          {children.map((child, index) => (
            <TreeRow
              key={child.path || child.name}
              node={child}
              expandedPaths={expandedPaths}
              selectedPath={selectedPath}
              onToggleExpand={onToggleExpand}
              onOpenPath={onOpenPath}
              depth={depth + 1}
              isLast={index === children.length - 1}
              ancestorLastFlags={[...ancestorLastFlags, isLast]}
            />
          ))}
        </ul>
      ) : null}
    </li>
  );
}

export function ExplorerTree({
  root,
  expandedPaths,
  selectedPath,
  onToggleExpand,
  onOpenPath,
  statusMessage,
}: ExplorerTreeProps) {
  if (statusMessage) {
    return <p className="px-3 py-2 text-[13px] text-[#6e6e6e]">{statusMessage}</p>;
  }
  if (!root?.children?.length) {
    return (
      <p className="px-3 py-2 text-[13px] text-[#6e6e6e]">No HTML or Markdown files found.</p>
    );
  }

  const children = root.children;
  return (
    <ul className="py-1">
      {children.map((node, index) => (
        <TreeRow
          key={node.path || node.name}
          node={node}
          expandedPaths={expandedPaths}
          selectedPath={selectedPath}
          onToggleExpand={onToggleExpand}
          onOpenPath={onOpenPath}
          depth={0}
          isLast={index === children.length - 1}
          ancestorLastFlags={[]}
        />
      ))}
    </ul>
  );
}
