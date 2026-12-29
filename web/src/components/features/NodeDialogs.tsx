import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Cloud, Copy, Cpu, KeyRound, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { copyToClipboard } from "../../lib/utils";
import type { FleetResponse, NodeRole, NodeSummary } from "../../types";
import { buildAgentSnippet } from "../../lib/agent";
import { Button } from "../ui/Button";
import { Dialog, DialogContent } from "../ui/Dialog";
import { Input } from "../ui/Input";
import { AnimatedTabs, type TabItem } from "../ui/Tabs";

export { buildAgentSnippet };

const ROLE_TABS: TabItem<NodeRole>[] = [
  { value: "vps", label: "VPS / Server", icon: <Cloud aria-hidden="true" className="h-3.5 w-3.5" /> },
  { value: "stb", label: "STB / ARM64", icon: <Cpu aria-hidden="true" className="h-3.5 w-3.5" /> },
];

async function copyText(label: string, text: string) {
  const ok = await copyToClipboard(text);
  if (ok) {
    toast.success(`${label} copied.`);
  } else {
    toast.error("Failed to copy. Please select and copy manually.");
  }
}

export function AddNodeDialog({
  open,
  defaultRole = "vps",
  onOpenChange,
  onCreated,
}: {
  open: boolean;
  defaultRole?: NodeRole;
  onOpenChange: (open: boolean) => void;
  onCreated: (nodeId: string, token: string, role: NodeRole) => void;
}) {
  const [nodeId, setNodeId] = useState("");
  const [nodeName, setNodeName] = useState("");
  const [role, setRole] = useState<NodeRole>(defaultRole);
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<{ id: string; name: string; role: NodeRole; token: string } | null>(null);

  useEffect(() => {
    if (open && !created) {
      setRole(defaultRole);
    }
  }, [open, defaultRole, created]);

  const reset = () => {
    onOpenChange(false);
    setNodeId("");
    setNodeName("");
    setRole(defaultRole);
    setCreated(null);
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setCreating(true);
    try {
      const res = await fetch("/api/nodes", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          id: nodeId.trim().toLowerCase(),
          name: nodeName.trim(),
          role,
        }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to register node");
      const createdRole: NodeRole = body.role === "stb" ? "stb" : "vps";
      setCreated({ ...body, role: createdRole });
      onCreated(body.id, body.token, createdRole);
      toast.success(`Node "${body.id}" (${createdRole.toUpperCase()}) created.`);
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setCreating(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(o) => !o && reset()}>
      <DialogContent title={created ? `Agent Setup: ${created.name}` : "Register Remote Node"} className="max-w-lg">
        {!created ? (
          <form onSubmit={handleCreate} className="space-y-4 p-4">
            <div className="space-y-1.5 text-xs">
              <span className="block font-medium text-[var(--fg-muted)]">Monitoring Category</span>
              <AnimatedTabs
                items={ROLE_TABS}
                value={role}
                onChange={setRole}
                variant="pill"
                size="sm"
                ariaLabel="Select node monitoring category"
              />
              <p className="text-[11px] text-[var(--fg-muted)]">
                {role === "stb"
                  ? "Appears under STB Monitoring (SoC thermal, ARM64 cores, edge workloads)."
                  : "Appears under VPS Monitoring (vCPU, swap, systemd daemons, server workloads)."}
              </p>
            </div>
            <label className="block text-xs">
              <span className="mb-1 block font-medium text-[var(--fg-muted)]">
                Node ID (lowercase, letters/numbers/hyphens)
              </span>
              <Input
                value={nodeId}
                onChange={(e) => setNodeId(e.target.value)}
                placeholder={role === "stb" ? "stb-office" : "vps-prod"}
                required
                autoFocus
                className="font-mono"
              />
            </label>
            <label className="block text-xs">
              <span className="mb-1 block font-medium text-[var(--fg-muted)]">Display Name</span>
              <Input
                value={nodeName}
                onChange={(e) => setNodeName(e.target.value)}
                placeholder={role === "stb" ? "STB Office" : "VPS Production"}
              />
            </label>
            <div className="flex justify-end gap-2">
              <Button variant="secondary" size="sm" onClick={reset}>
                Cancel
              </Button>
              <Button type="submit" variant="primary" size="sm" disabled={creating || !nodeId.trim()}>
                {creating ? "Creating..." : "Create Node"}
              </Button>
            </div>
          </form>
        ) : (
          <div className="space-y-3 p-4 text-xs">
            <div className="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-amber-800 dark:text-amber-200">
              Save this bearer token now. You can rotate and generate a new one anytime from Edit or the waiting card.
            </div>
            <div className="flex items-center gap-2">
              <code className="flex-1 truncate rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] px-3 py-2 font-mono">
                {created.token}
              </code>
              <Button variant="secondary" size="sm" onClick={() => copyText("Token", created.token)}>
                <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                Copy
              </Button>
            </div>
            <div>
              <div className="mb-1 flex items-center justify-between">
                <span className="font-medium text-[var(--fg-muted)]">systemd setup command (run on remote server)</span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => copyText("Command", buildAgentSnippet(created.id, created.token))}
                >
                  <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                  Copy
                </Button>
              </div>
              <pre className="max-h-48 overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-3 font-mono text-[11px] leading-relaxed">
                {buildAgentSnippet(created.id, created.token)}
              </pre>
            </div>
            <div className="flex justify-end">
              <Button variant="primary" size="sm" onClick={reset}>
                Done
              </Button>
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}

export function DeleteNodeDialog({
  node,
  onClose,
  onDeleted,
}: {
  node: NodeSummary | null;
  onClose: () => void;
  onDeleted: (deletedId: string) => void;
}) {
  const queryClient = useQueryClient();
  const [deleting, setDeleting] = useState(false);

  const handleConfirm = async () => {
    if (!node || node.is_local) return;
    setDeleting(true);
    try {
      const res = await fetch(`/api/nodes/${encodeURIComponent(node.id)}`, { method: "DELETE" });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to remove node");
      queryClient.setQueryData<FleetResponse>(["fleet"], (prev) =>
        prev
          ? { ...prev, nodes: prev.nodes.filter((n) => n.summary.id !== node.id) }
          : prev
      );
      toast.success(`Node "${node.name}" removed.`);
      onClose();
      onDeleted(node.id);
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setDeleting(false);
    }
  };

  return (
    <Dialog open={node !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent title={`Remove node ${node?.name ?? ""}?`} className="max-w-sm">
        <div className="space-y-4 p-4 text-xs text-[var(--fg-muted)]">
          <p>
            This permanently revokes the agent token and deletes stored telemetry history for{" "}
            <span className="font-mono text-[var(--fg)]">{node?.id}</span>.
          </p>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" size="sm" onClick={onClose}>
              Cancel
            </Button>
            <Button
              variant="danger"
              size="sm"
              disabled={!node || deleting}
              onClick={handleConfirm}
            >
              <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
              {deleting ? "Removing..." : "Remove Node"}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}

export function EditNodeDialog({
  node,
  onClose,
  onChanged,
  onTokenIssued,
  onRequestDelete,
}: {
  node: NodeSummary | null;
  onClose: () => void;
  onChanged: () => void;
  onTokenIssued: (nodeId: string, token: string) => void;
  onRequestDelete?: (node: NodeSummary) => void;
}) {
  const queryClient = useQueryClient();
  const [editName, setEditName] = useState("");
  const [editRole, setEditRole] = useState<NodeRole>("vps");
  const [saving, setSaving] = useState(false);
  const [rotating, setRotating] = useState(false);
  const [rotatedToken, setRotatedToken] = useState<string | null>(null);

  useEffect(() => {
    if (node) {
      setEditName(node.name);
      setEditRole(node.role ?? (node.is_local ? "stb" : "vps"));
      setRotatedToken(null);
    }
  }, [node]);

  const handleRename = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!node) return;
    setSaving(true);
    try {
      const res = await fetch(`/api/nodes/${encodeURIComponent(node.id)}`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: editName.trim(), role: editRole }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to update node");
      const nextName = typeof body.name === "string" && body.name ? body.name : editName.trim();
      const nextRole = (body.role === "stb" || body.role === "vps" ? body.role : editRole) as NodeRole;
      queryClient.setQueryData<FleetResponse>(["fleet"], (prev) =>
        prev
          ? {
              ...prev,
              nodes: prev.nodes.map((n) =>
                n.summary.id === node.id
                  ? { ...n, summary: { ...n.summary, name: nextName, role: nextRole } }
                  : n
              ),
            }
          : prev
      );
      toast.success("Node settings updated.");
      onChanged();
      if (node.is_local) onClose();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleRotate = async () => {
    if (!node || node.is_local) return;
    setRotating(true);
    try {
      const res = await fetch(`/api/nodes/${encodeURIComponent(node.id)}/rotate`, { method: "POST" });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to rotate token");
      setRotatedToken(body.token);
      onTokenIssued(node.id, body.token);
      onChanged();
      toast.success("New agent token generated.");
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setRotating(false);
    }
  };

  return (
    <Dialog open={node !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent title={`Edit Node: ${node?.id ?? ""}`} className="max-w-lg">
        <div className="space-y-4 p-4 text-xs">
          <form onSubmit={handleRename} className="space-y-3">
            <label className="block">
              <span className="mb-1 block font-medium text-[var(--fg-muted)]">Display Name</span>
              <Input value={editName} onChange={(e) => setEditName(e.target.value)} required autoFocus />
            </label>
            <div className="space-y-1.5">
              <span className="block font-medium text-[var(--fg-muted)]">Monitoring Category</span>
              <AnimatedTabs
                items={ROLE_TABS}
                value={editRole}
                onChange={setEditRole}
                variant="pill"
                size="sm"
                ariaLabel="Edit node monitoring category"
              />
            </div>
            <div className="flex justify-end gap-2">
              <Button variant="secondary" size="sm" onClick={onClose}>
                Close
              </Button>
              <Button type="submit" variant="primary" size="sm" disabled={saving || !editName.trim()}>
                {saving ? "Saving..." : "Save Changes"}
              </Button>
            </div>
          </form>

          {node && !node.is_local && (
            <div className="space-y-2.5 border-t border-[var(--border)] pt-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <div className="font-semibold text-[var(--fg)]">Agent Token</div>
                  <p className="text-[var(--fg-muted)]">
                    Rotate the bearer token if lost (immediately invalidates the previous token).
                  </p>
                </div>
                <Button variant="secondary" size="sm" disabled={rotating} onClick={handleRotate}>
                  <KeyRound aria-hidden="true" className="h-3.5 w-3.5" />
                  {rotating ? "Generating..." : "Rotate Token"}
                </Button>
              </div>

              {rotatedToken && (
                <div className="space-y-2">
                  <div className="flex items-center gap-2">
                    <code className="flex-1 truncate rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] px-3 py-2 font-mono">
                      {rotatedToken}
                    </code>
                    <Button variant="secondary" size="sm" onClick={() => copyText("Token", rotatedToken)}>
                      <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                      Copy
                    </Button>
                  </div>
                  <div className="flex items-center justify-between">
                    <span className="font-medium text-[var(--fg-muted)]">Updated systemd setup command</span>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => copyText("Command", buildAgentSnippet(node.id, rotatedToken))}
                    >
                      <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                      Copy
                    </Button>
                  </div>
                  <pre className="max-h-44 overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-3 font-mono text-[11px] leading-relaxed">
                    {buildAgentSnippet(node.id, rotatedToken)}
                  </pre>
                </div>
              )}

              {onRequestDelete && (
                <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border)] pt-3">
                  <div>
                    <div className="font-semibold text-red-600 dark:text-red-400">Remove Node</div>
                    <p className="text-[var(--fg-muted)]">
                      Revoke agent token and delete stored history for this node.
                    </p>
                  </div>
                  <Button
                    variant="danger"
                    size="sm"
                    onClick={() => {
                      onClose();
                      onRequestDelete(node);
                    }}
                  >
                    <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
                    Remove
                  </Button>
                </div>
              )}
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}

export function WaitingNodeCard({
  nodeId,
  issuedToken,
  onTokenIssued,
  onRotated,
}: {
  nodeId: string;
  issuedToken?: string;
  onTokenIssued: (nodeId: string, token: string) => void;
  onRotated: () => void;
}) {
  const [rotating, setRotating] = useState(false);

  const rotate = async () => {
    setRotating(true);
    try {
      const res = await fetch(`/api/nodes/${encodeURIComponent(nodeId)}/rotate`, { method: "POST" });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to generate token");
      onTokenIssued(nodeId, body.token);
      onRotated();
      toast.success("New token generated.");
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setRotating(false);
    }
  };

  const snippet = buildAgentSnippet(nodeId, issuedToken || "<PASTE_TOKEN_HERE>");

  return (
    <div className="space-y-4 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-5 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-sm font-semibold text-[var(--fg)]">
            Waiting for first heartbeat from <span className="font-mono">{nodeId}</span>
          </h2>
          <p className="mt-1 text-[var(--fg-muted)]">
            Install and start <code>lantern-agent</code> on your remote host using the setup command below.
          </p>
        </div>
        <Button variant="secondary" size="sm" disabled={rotating} onClick={rotate}>
          <KeyRound aria-hidden="true" className="h-3.5 w-3.5" />
          {rotating ? "Generating..." : issuedToken ? "Regenerate Token" : "Generate New Token"}
        </Button>
      </div>

      <div>
        <div className="mb-1.5 flex items-center justify-between">
          <span className="font-medium text-[var(--fg-muted)]">
            {issuedToken
              ? "Ready-to-run systemd setup command"
              : "Template command (click Generate New Token above if needed)"}
          </span>
          <Button variant="ghost" size="sm" onClick={() => copyText("Command", snippet)}>
            <Copy aria-hidden="true" className="h-3.5 w-3.5" />
            Copy
          </Button>
        </div>
        <pre className="max-h-64 overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-3 font-mono text-[11px] leading-relaxed text-[var(--fg)]">
          {snippet}
        </pre>
      </div>
    </div>
  );
}
