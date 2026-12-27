import { useRef, useState } from "react";
import * as SelectPrimitive from "@radix-ui/react-select";
import { Check, ChevronDown } from "lucide-react";
import { cn } from "../../lib/utils";

export interface SelectOption {
  value: string;
  label: string;
}

interface SelectProps {
  value: string;
  onValueChange: (value: string) => void;
  options: SelectOption[];
  variant?: "ghost" | "bordered";
  placeholder?: string;
  ariaLabel?: string;
  className?: string;
  disabled?: boolean;
}

export function Select({
  value,
  onValueChange,
  options,
  variant = "bordered",
  placeholder,
  ariaLabel,
  className,
  disabled,
}: SelectProps) {
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const suppressOpenRef = useRef(false);

  const suppressBriefly = () => {
    suppressOpenRef.current = true;
    window.setTimeout(() => {
      suppressOpenRef.current = false;
    }, 280);
  };

  const handleOpenChange = (next: boolean) => {
    if (next && suppressOpenRef.current) return;
    setOpen(next);
  };

  return (
    <SelectPrimitive.Root
      open={open}
      onOpenChange={handleOpenChange}
      value={value}
      onValueChange={onValueChange}
      disabled={disabled}
    >
      <SelectPrimitive.Trigger
        ref={triggerRef}
        aria-label={ariaLabel}
        onPointerDown={(e) => {
          if (open) {
            e.preventDefault();
            suppressBriefly();
            setOpen(false);
          }
        }}
        onClick={(e) => {
          if (open) {
            e.preventDefault();
            suppressBriefly();
            setOpen(false);
          }
        }}
        className={cn(
          "inline-flex min-h-[36px] touch-manipulation items-center justify-between gap-2 rounded-md px-2.5 text-xs font-medium outline-none transition-colors",
          "focus-visible:ring-2 focus-visible:ring-[var(--accent)]",
          "disabled:cursor-not-allowed disabled:opacity-50",
          variant === "ghost"
            ? "bg-transparent text-[var(--fg-muted)] hover:bg-[var(--surface-muted)] hover:text-[var(--fg)]"
            : "border border-[var(--border)] bg-[var(--surface-muted)] text-[var(--fg)] hover:border-[var(--accent)]",
          className
        )}
      >
        <SelectPrimitive.Value placeholder={placeholder} />
        <SelectPrimitive.Icon asChild>
          <ChevronDown
            aria-hidden="true"
            className={cn("h-3.5 w-3.5 opacity-70 transition-transform", open && "rotate-180")}
          />
        </SelectPrimitive.Icon>
      </SelectPrimitive.Trigger>

      <SelectPrimitive.Portal>
        <SelectPrimitive.Content
          position="popper"
          sideOffset={6}
          align="end"
          onPointerDownOutside={(e) => {
            const target = e.target as Node | null;
            if (triggerRef.current && target && triggerRef.current.contains(target)) {
              e.preventDefault();
              suppressBriefly();
              setOpen(false);
            }
          }}
          className="z-50 min-w-[7.5rem] overflow-hidden rounded-lg border border-[var(--border)] bg-[var(--surface)] p-1 text-[var(--fg)] shadow-lg"
        >
          <SelectPrimitive.Viewport>
            {options.map((opt) => (
              <SelectPrimitive.Item
                key={opt.value}
                value={opt.value}
                className={cn(
                  "relative flex cursor-pointer select-none items-center rounded-md py-1.5 pl-7 pr-3 text-xs font-medium outline-none transition-colors",
                  "data-[highlighted]:bg-[var(--surface-muted)] data-[highlighted]:text-[var(--fg)]",
                  "data-[state=checked]:text-[var(--accent)]"
                )}
              >
                <span className="absolute left-2 flex h-3.5 w-3.5 items-center justify-center">
                  <SelectPrimitive.ItemIndicator>
                    <Check aria-hidden="true" className="h-3.5 w-3.5" />
                  </SelectPrimitive.ItemIndicator>
                </span>
                <SelectPrimitive.ItemText>{opt.label}</SelectPrimitive.ItemText>
              </SelectPrimitive.Item>
            ))}
          </SelectPrimitive.Viewport>
        </SelectPrimitive.Content>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  );
}
