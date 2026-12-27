import { forwardRef, type InputHTMLAttributes, type ReactNode } from "react";
import { cn } from "../../lib/utils";

export interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  icon?: ReactNode;
}

export const Input = forwardRef<HTMLInputElement, InputProps>(
  function Input({ className, icon, type = "text", ...props }, ref) {
    const base = cn(
      "min-h-[36px] w-full rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] px-3 text-xs text-[var(--fg)] shadow-xs transition-colors outline-none",
      "placeholder:text-[var(--fg-muted)]",
      "focus-visible:border-[var(--accent)] focus-visible:ring-2 focus-visible:ring-[var(--accent)]/25",
      "disabled:cursor-not-allowed disabled:opacity-50",
      type === "number" && "tabular-nums",
      icon && "pl-8",
      className
    );

    if (icon) {
      return (
        <div className="relative w-full">
          <span
            aria-hidden="true"
            className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--fg-muted)]"
          >
            {icon}
          </span>
          <input ref={ref} type={type} className={base} {...props} />
        </div>
      );
    }

    return <input ref={ref} type={type} className={base} {...props} />;
  }
);
