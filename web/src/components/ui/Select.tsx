import { useRef, useState, type ReactNode } from "react";
import * as SelectPrimitive from "@radix-ui/react-select";
import { Check, ChevronDown } from "lucide-react";
import { cn } from "../../lib/utils";

export interface SelectOption {
  value: string;
  label: string;
  icon?: ReactNode;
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
  const suppressOpenUntilRef = useRef(0);

  const suppressBriefly = () => {
    suppressOpenUntilRef.current = Date.now() + 450;
  };

  const isEventInsideTrigger = (e: Event): boolean => {
    const trigger = triggerRef.current;
    if (!trigger) return false;
    const target = e.target as Node | null;
    if (target && trigger.contains(target)) return true;

    const orig = (e as CustomEvent<{ originalEvent?: Event }>).detail?.originalEvent ?? e;
    let clientX: number | undefined;
    let clientY: number | undefined;
    if ("clientX" in orig && typeof (orig as PointerEvent).clientX === "number") {
      clientX = (orig as PointerEvent).clientX;
      clientY = (orig as PointerEvent).clientY;
    } else if ("touches" in orig && (orig as TouchEvent).touches?.length) {
      clientX = (orig as TouchEvent).touches[0].clientX;
      clientY = (orig as TouchEvent).touches[0].clientY;
    } else if ("changedTouches" in orig && (orig as TouchEvent).changedTouches?.length) {
      clientX = (orig as TouchEvent).changedTouches[0].clientX;
      clientY = (orig as TouchEvent).changedTouches[0].clientY;
    }

    if (clientX === undefined || clientY === undefined) return false;
    const rect = trigger.getBoundingClientRect();
    return clientX >= rect.left && clientX <= rect.right && clientY >= rect.top && clientY <= rect.bottom;
  };

  const handleOpenChange = (next: boolean) => {
    if (next && Date.now() < suppressOpenUntilRef.current) return;
    setOpen(next);
  };

  const selectedOption = options.find((o) => o.value === value);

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
          "inline-flex min-h-[36px] touch-manipulation items-center justify-between gap-2 rounded-md px-2.5 text-xs font-medium leading-none outline-none",
          "focus-visible:ring-2 focus-visible:ring-[var(--accent)]",
          "disabled:cursor-not-allowed disabled:opacity-50",
          variant === "ghost"
            ? "bg-transparent text-[var(--fg-muted)] hover:bg-[var(--surface-muted)] hover:text-[var(--fg)]"
            : "border border-[var(--border)] bg-[var(--surface-muted)] text-[var(--fg)] hover:border-[var(--accent)]",
          className
        )}
      >
        <span className="flex min-w-0 items-center gap-1.5">
          {selectedOption?.icon}
          <span className="truncate leading-4">
            <SelectPrimitive.Value placeholder={placeholder}>
              {selectedOption?.label}
            </SelectPrimitive.Value>
          </span>
        </span>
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
            if (isEventInsideTrigger(e)) {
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
                  "relative flex cursor-pointer select-none items-center gap-1.5 rounded-md py-1.5 pl-7 pr-3 text-xs font-medium outline-none",
                  "data-[highlighted]:bg-[var(--surface-muted)] data-[highlighted]:text-[var(--fg)]",
                  "data-[state=checked]:text-[var(--accent)]"
                )}
              >
                <span className="absolute left-2 flex h-3.5 w-3.5 items-center justify-center">
                  <SelectPrimitive.ItemIndicator>
                    <Check aria-hidden="true" className="h-3.5 w-3.5" />
                  </SelectPrimitive.ItemIndicator>
                </span>
                {opt.icon}
                <SelectPrimitive.ItemText>{opt.label}</SelectPrimitive.ItemText>
              </SelectPrimitive.Item>
            ))}
          </SelectPrimitive.Viewport>
        </SelectPrimitive.Content>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  );
}
