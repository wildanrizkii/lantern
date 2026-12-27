import { useEffect, useRef, useState } from "react";
import { Eye, EyeOff, Lock } from "lucide-react";
import { Button } from "./ui/Button";
import { Input } from "./ui/Input";
import { LanternLogo } from "./ui/LanternLogo";

interface Props {
  onSuccess: () => void;
}

export function LoginScreen({ onSuccess }: Props) {
  const [password, setPassword] = useState("");
  const [show, setShow] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    window.scrollTo(0, 0);
    if (window.matchMedia?.("(pointer: fine)").matches) {
      inputRef.current?.focus();
    }
  }, []);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      const res = await fetch("/api/auth/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ password }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        setError(body.error || "Sign in failed");
        return;
      }
      onSuccess();
    } catch {
      setError("Unable to reach server");
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="flex min-h-dvh items-center justify-center bg-[var(--bg)] px-4 py-6 text-[var(--fg)]">
      <div className="w-full max-w-sm rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-6 shadow-xl">
        <div className="mb-6 flex flex-col items-center text-center">
          <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-2xl bg-teal-500/12 text-[var(--accent)] ring-1 ring-[var(--accent)]/20">
            <LanternLogo className="h-7 w-7" />
          </div>
          <h1
            style={{ fontFamily: '"Bahnschrift", "Avenir Next", "Segoe UI", system-ui, sans-serif' }}
            className="text-2xl font-semibold tracking-[0.06em] text-[var(--fg)]"
          >
            lantern<span className="text-amber-500">.</span>
          </h1>
          <p className="mt-1 text-xs text-[var(--fg-muted)]">Enter your password or PIN to continue</p>
        </div>

        <form onSubmit={submit} className="space-y-4">
          <label className="block">
            <span className="mb-1.5 flex items-center gap-1.5 text-xs font-medium text-[var(--fg-muted)]">
              <Lock aria-hidden="true" className="h-3.5 w-3.5" />
              Password / PIN
            </span>
            <div className="relative">
              <Input
                ref={inputRef}
                type={show ? "text" : "password"}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                placeholder="Enter password"
                className="min-h-[44px] pr-10 text-sm"
              />
              <button
                type="button"
                onClick={() => setShow((v) => !v)}
                aria-label={show ? "Hide password" : "Show password"}
                className="absolute right-2 top-1/2 -translate-y-1/2 rounded-md p-1.5 text-[var(--fg-muted)] hover:text-[var(--fg)]"
              >
                {show ? <Eye aria-hidden="true" className="h-4 w-4" /> : <EyeOff aria-hidden="true" className="h-4 w-4" />}
              </button>
            </div>
          </label>

          {error && (
            <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-700 dark:text-rose-300">
              {error}
            </div>
          )}

          <Button
            type="submit"
            variant="primary"
            disabled={loading || !password}
            className="min-h-[44px] w-full text-sm font-semibold"
          >
            {loading ? "Verifying..." : "Sign In"}
          </Button>
        </form>

        <p className="mt-4 text-center text-[11px] text-[var(--fg-muted)]">
          Protected with HttpOnly sessions and a 5-attempt / 5-minute lockout.
        </p>
      </div>
    </div>
  );
}
