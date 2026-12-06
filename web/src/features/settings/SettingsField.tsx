import type { ReactNode } from "react";

export type SettingsFieldProps = {
  label: string;
  caption: string;
  children: ReactNode;
  error?: string | null;
  labelId?: string;
  after?: ReactNode;
  omitLabel?: boolean;
};

export function SettingsField({
  label,
  caption,
  children,
  error,
  labelId,
  after,
  omitLabel = false,
}: SettingsFieldProps) {
  return (
    <div className="flex flex-col">
      {omitLabel ? (
        children
      ) : labelId ? (
        <>
          <span id={labelId} className="text-body text-fg">
            {label}
          </span>
          <div className="mt-2">{children}</div>
        </>
      ) : (
        <label className="flex flex-col gap-2 text-body text-fg">
          {label}
          {children}
        </label>
      )}
      <p className="mt-1 text-caption text-muted">{caption}</p>
      {error ? <p role="alert">{error}</p> : null}
      {after}
    </div>
  );
}
