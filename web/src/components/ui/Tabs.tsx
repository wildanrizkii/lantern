import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";

export interface TabItem<T extends string> {
  value: T;
  label: string;
  icon?: React.ReactNode;
}

interface AnimatedTabsProps<T extends string> {
  items: TabItem<T>[];
  value: T;
  onChange: (value: T) => void;
  variant?: "underline" | "pill";
  size?: "sm" | "md";
  ariaLabel?: string;
  className?: string;
}

export function AnimatedTabs<T extends string>({
  items,
  value,
  onChange,
  variant = "pill",
  size = "sm",
  ariaLabel,
  className = "",
}: AnimatedTabsProps<T>) {
  const containerRef = useRef<HTMLDivElement>(null);
  const itemRefs = useRef<Record<string, HTMLButtonElement | null>>({});
  const [indicator, setIndicator] = useState({ left: 0, width: 0, ready: false, animate: false });

  const updateIndicator = useCallback((shouldAnimate = true) => {
    const el = itemRefs.current[value];
    if (!el) return;
    const nextLeft = variant === "underline" ? el.offsetLeft + 8 : el.offsetLeft;
    const nextWidth = variant === "underline" ? Math.max(el.offsetWidth - 16, 16) : el.offsetWidth;
    setIndicator((prev) => ({
      left: nextLeft,
      width: nextWidth,
      ready: true,
      animate: prev.ready && shouldAnimate,
    }));
  }, [value, variant]);

  useLayoutEffect(() => {
    updateIndicator(true);
  }, [updateIndicator, items.length]);

  useEffect(() => {
    const container = containerRef.current;
    const onResize = () => updateIndicator(false);
    if (!container || typeof ResizeObserver === "undefined") {
      window.addEventListener("resize", onResize);
      return () => window.removeEventListener("resize", onResize);
    }
    const ro = new ResizeObserver(onResize);
    ro.observe(container);
    window.addEventListener("resize", onResize);
    return () => {
      ro.disconnect();
      window.removeEventListener("resize", onResize);
    };
  }, [updateIndicator]);

  if (variant === "underline") {
    return (
      <div
        ref={containerRef}
        role="tablist"
        aria-label={ariaLabel}
        className={`no-scrollbar relative flex items-center gap-1 overflow-x-auto overflow-y-hidden md:overflow-x-clip ${className}`}
      >
        {items.map((item) => {
          const active = item.value === value;
          return (
            <button
              key={item.value}
              ref={(el) => {
                itemRefs.current[item.value] = el;
              }}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => onChange(item.value)}
              className={`inline-flex shrink-0 items-center gap-2 px-3 text-sm font-medium transition-colors ${
                size === "md" ? "min-h-[44px] md:min-h-[56px]" : "min-h-[40px]"
              } ${
                active
                  ? "text-[var(--fg)]"
                  : "text-[var(--fg-muted)] hover:text-[var(--fg)]"
              }`}
            >
              {item.icon}
              <span>{item.label}</span>
            </button>
          );
        })}
        {indicator.ready && (
          <span
            aria-hidden="true"
            className={`pointer-events-none absolute bottom-0 left-0 h-[2px] rounded-full bg-[var(--accent)] ${
              indicator.animate ? "tab-indicator" : ""
            }`}
            style={{
              width: `${indicator.width}px`,
              transform: `translateX(${indicator.left}px)`,
            }}
          />
        )}
      </div>
    );
  }

  return (
    <div
      ref={containerRef}
      role="tablist"
      aria-label={ariaLabel}
      className={`relative inline-flex items-center gap-0.5 rounded-lg border border-[var(--border)] bg-[var(--surface-high)] p-1 text-xs dark:bg-[var(--bg)] ${className}`}
    >
      {indicator.ready && (
        <span
          aria-hidden="true"
          className={`pointer-events-none absolute bottom-1 top-1 left-0 rounded-md bg-[var(--surface)] shadow-sm ring-1 ring-[var(--border-strong)]/60 dark:bg-[var(--surface-high)] dark:ring-[var(--border-strong)] ${
            indicator.animate ? "tab-indicator" : ""
          }`}
          style={{
            width: `${indicator.width}px`,
            transform: `translateX(${indicator.left}px)`,
          }}
        />
      )}
      {items.map((item) => {
        const active = item.value === value;
        return (
          <button
            key={item.value}
            ref={(el) => {
              itemRefs.current[item.value] = el;
            }}
            type="button"
            role="tab"
            aria-selected={active}
            onClick={() => onChange(item.value)}
            className={`relative z-10 inline-flex shrink-0 items-center gap-1.5 rounded-md px-3 font-medium transition-colors ${
              size === "md" ? "min-h-[36px] text-sm" : "min-h-[30px] text-xs"
            } ${
              active
                ? "text-[var(--fg)]"
                : "text-[var(--fg-muted)] hover:text-[var(--fg)]"
            }`}
          >
            {item.icon}
            <span>{item.label}</span>
          </button>
        );
      })}
    </div>
  );
}
