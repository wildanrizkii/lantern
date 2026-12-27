interface LanternLogoProps {
  className?: string;
}

export function LanternLogo({ className = "h-5 w-5" }: LanternLogoProps) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 32 32"
      fill="none"
      aria-hidden="true"
      className={className}
    >
      <path d="M12.5 7.5a3.5 3.5 0 0 1 7 0" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" />
      <rect x="9.5" y="10" width="13" height="14.5" rx="3" stroke="currentColor" strokeWidth="2.4" />
      <path d="M10.5 7.5h11M11 27h10" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" />
      <path d="M16 14.2c1.5 1.8 2.2 3.1 2.2 4.3a2.2 2.2 0 1 1-4.4 0c0-1.2.7-2.5 2.2-4.3Z" fill="#f59e0b" />
    </svg>
  );
}
