import type { ReactNode } from "react";

export type SettingsGroupDensity = "heading" | "label" | "toggle";

const contentGap: Record<SettingsGroupDensity, string> = {
  heading: "mt-3",
  label: "mt-2",
  toggle: "mt-1",
};

export function SettingsGroup({
  title,
  titleId,
  htmlFor,
  density = "heading",
  aside,
  children,
}: {
  title: string;
  titleId?: string;
  htmlFor?: string;
  density?: SettingsGroupDensity;
  aside?: ReactNode;
  children: ReactNode;
}) {
  const className = "text-body font-semibold text-fg";
  const heading = htmlFor ? (
    <label id={titleId} htmlFor={htmlFor} className={className}>
      {title}
    </label>
  ) : (
    <div id={titleId} className={className}>
      {title}
    </div>
  );
  return (
    <section className="rounded-[8px] border border-split bg-subtle p-3">
      <div className="flex items-center justify-between gap-2">{heading}{aside}</div>
      <div className={contentGap[density]}>{children}</div>
    </section>
  );
}
