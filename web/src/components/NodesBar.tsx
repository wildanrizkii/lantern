import { useState } from "react";
import { Copy, KeyRound, Pencil, Plus, Server, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { copyToClipboard } from "../lib/utils";
import type { NodeSummary } from "../types";
import { Button } from "./ui/Button";
import { Dialog, DialogContent } from "./ui/Dialog";
import { Input } from "./ui/Input";
import { Select } from "./ui/Select";

export function buildAgentSnippet(nodeId: string, token: string): string {
  const hubOrigin = window.location.origin;
  return `cat <<'EOF' > /etc/lantern-agent.env
LANTERN_MODE=agent
LANTERN_HUB_URL=${hubOrigin}
LANTERN_NODE_ID=${nodeId}
LANTERN_NODE_TOKEN=${token}
LANTERN_INTERVAL_SEC=15
EOF
chmod 600 /etc/lantern-agent.env

cat <<'EOF' > /etc/systemd/system/lantern-agent.service
[Unit]
Description=lantern Agent
After=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/lantern-agent --mode=agent
EnvironmentFile=/etc/lantern-agent.env
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload && systemctl enable --now lantern-agent`;
}

interface Props {
  nodes: NodeSummary[];
  selectedNode: string;
  onSelectNode: (id: string) => void;
  onNodesChanged: () => void;
  onTokenIssued?: (nodeId: string, token: string) => void;
}

export function NodesBar({
  nodes,
  selectedNode,
  onSelectNode,
  onNodesChanged,
  onTokenIssued,
}: Props) {
  const [addOpen, setAddOpen] = useState(false);
  const [nodeId, setNodeId] = useState("");
  const [nodeName, setNodeName] = useState("");
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<{ id: string; name: string; token: string } | null>(null);

  const [editOpen, setEditOpen] = useState(false);
  const [editName, setEditName] = useState("");
  const [savingEdit, setSavingEdit] = useState(false);
  const [rotating, setRotating] = useState(false);
  const [rotatedToken, setRotatedToken] = useState<string | null>(null);

  const [deleting, setDeleting] = useState(false);

  const current = nodes.find((n) => n.id === selectedNode);
  const isRemote = Boolean(current && !current.is_local);

  const resetAddDialog = () => {
    setAddOpen(false);
    setNodeId("");
    setNodeName("");
    setCreated(null);
  };

  const openEditDialog = () => {
    if (!current) return;
    setEditName(current.name);
    setRotatedToken(null);
    setEditOpen(true);
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setCreating(true);
    try {
      const res = await fetch("/api/nodes", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: nodeId.trim().toLowerCase(), name: nodeName.trim() }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to register node");
      setCreated(body);
      onTokenIssued?.(body.id, body.token);
      onSelectNode(body.id);
      onNodesChanged();
      toast.success(`Node "${body.id}" created.`);
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setCreating(false);
    }
  };

  const handleRename = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!current) return;
    setSavingEdit(true);
    try {
      const res = await fetch(`/api/nodes/${encodeURIComponent(current.id)}`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: editName.trim() }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to rename node");
      toast.success("Node name updated.");
      onNodesChanged();
      if (!isRemote) {
        setEditOpen(false);
      }
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSavingEdit(false);
    }
  };

  const handleRotateToken = async () => {
    if (!current || current.is_local) return;
    setRotating(true);
    try {
      const res = await fetch(`/api/nodes/${encodeURIComponent(current.id)}/rotate`, {
        method: "POST",
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to rotate token");
      setRotatedToken(body.token);
      onTokenIssued?.(current.id, body.token);
      onNodesChanged();
      toast.success("New agent token generated.");
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setRotating(false);
    }
  };

  const handleDelete = async () => {
    if (!current || current.is_local) return;
    setDeleting(true);
    try {
      const res = await fetch(`/api/nodes/${encodeURIComponent(current.id)}`, {
        method: "DELETE",
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || "Failed to remove node");
      toast.success(`Node "${current.id}" removed.`);
      onSelectNode("local");
      onNodesChanged();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setDeleting(false);
    }
  };

  const copyText = async (label: string, text: string) => {
    const ok = await copyToClipboard(text);
    if (ok) {
      toast.success(`${label} copied.`);
    } else {
      toast.error("Failed to copy. Please select and copy manually.");
    }
  };

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 py-2.5">
      <div className="flex flex-wrap items-center gap-2.5">
        <span className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--fg-muted)]">
          <Server aria-hidden="true" className="h-3.5 w-3.5 text-[var(--accent)]" />
          Node
        </span>
        <Select
          ariaLabel="Select monitored node"
          value={selectedNode}
          onValueChange={onSelectNode}
          options={nodes.map((n) => ({
            value: n.id,
            label: `${n.name} (${n.status})`,
          }))}
          className="min-w-[190px]"
        />
        {current && (
          <span
            className={`rounded-md px-2 py-0.5 text-[11px] font-semibold uppercase ${
              current.status === "online"
                ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                : current.status === "stale"
                ? "bg-amber-500/15 text-amber-800 dark:text-amber-300"
                : "bg-rose-500/15 text-rose-700 dark:text-rose-300"
            }`}
          >
            {current.status}
          </span>
        )}
      </div>

      <div className="flex items-center gap-1.5">
        {current && (
          <Button variant="secondary" size="sm" onClick={openEditDialog}>
            <Pencil aria-hidden="true" className="h-3.5 w-3.5" />
            Edit
          </Button>
        )}
        {isRemote && (
          <Button variant="danger" size="sm" onClick={handleDelete} disabled={deleting}>
            <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
            Remove
          </Button>
        )}
        <Button variant="secondary" size="sm" onClick={() => setAddOpen(true)}>
          <Plus aria-hidden="true" className="h-3.5 w-3.5" />
          Add Node
        </Button>
      </div>

      {/* Add Node Dialog */}
      <Dialog open={addOpen} onOpenChange={(open) => !open && resetAddDialog()}>
        <DialogContent title={created ? `Agent Setup: ${created.name}` : "Register Remote Node"} className="max-w-lg">
          {!created ? (
            <form onSubmit={handleCreate} className="space-y-4 p-4">
              <label className="block text-xs">
                <span className="mb-1 block font-medium text-[var(--fg-muted)]">
                  Node ID (lowercase, letters/numbers/hyphens)
                </span>
                <Input
                  value={nodeId}
                  onChange={(e) => setNodeId(e.target.value)}
                  placeholder="vps-adora"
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
                  placeholder="VPS Adora"
                />
              </label>
              <div className="flex justify-end gap-2">
                <Button variant="secondary" size="sm" onClick={resetAddDialog}>
                  Cancel
                </Button>
                <Button type="submit" variant="primary" size="sm" disabled={creating || !nodeId.trim()}>
                  {creating ? "Creating..." : "Create Node"}
                </Button>
              </div>
            </form>
          ) : (
            <div className="space-y-3 p-4 text-xs">
              <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-amber-800 dark:text-amber-200">
                Save this token now. You can also generate a new one anytime from Edit or the waiting card.
              </div>
              <div className="flex items-center gap-2">
                <code className="flex-1 truncate rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] px-3 py-2 font-mono">
                  {created.token}
                </code>
                <Button variant="secondary" size="sm" onClick={() => copyText("Token", created.token)}>
                  <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                  Copy
                </Button>
              </div>
              <div>
                <div className="mb-1 flex items-center justify-between">
                  <span className="font-medium text-[var(--fg-muted)]">systemd setup command (run on VPS)</span>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => copyText("Command", buildAgentSnippet(created.id, created.token))}
                  >
                    <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                    Copy
                  </Button>
                </div>
                <pre className="max-h-48 overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] p-3 font-mono text-[11px] leading-relaxed">
                  {buildAgentSnippet(created.id, created.token)}
                </pre>
              </div>
              <div className="flex justify-end">
                <Button variant="primary" size="sm" onClick={resetAddDialog}>
                  Done
                </Button>
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>

      {/* Edit Node Dialog */}
      <Dialog open={editOpen} onOpenChange={(open) => !open && setEditOpen(false)}>
        <DialogContent title={`Edit Node: ${current?.id ?? ""}`} className="max-w-lg">
          <div className="space-y-4 p-4 text-xs">
            <form onSubmit={handleRename} className="space-y-3">
              <label className="block">
                <span className="mb-1 block font-medium text-[var(--fg-muted)]">Display Name</span>
                <Input
                  value={editName}
                  onChange={(e) => setEditName(e.target.value)}
                  required
                  autoFocus
                />
              </label>
              <div className="flex justify-end gap-2">
                <Button variant="secondary" size="sm" onClick={() => setEditOpen(false)}>
                  Close
                </Button>
                <Button type="submit" variant="primary" size="sm" disabled={savingEdit || !editName.trim()}>
                  {savingEdit ? "Saving..." : "Save Name"}
                </Button>
              </div>
            </form>

            {isRemote && current && (
              <div className="space-y-2.5 border-t border-[var(--border)] pt-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <div className="font-semibold text-[var(--fg)]">Agent Token</div>
                    <p className="text-[var(--fg-muted)]">
                      Generate a new token if you lost the previous one (invalidates the old token).
                    </p>
                  </div>
                  <Button variant="secondary" size="sm" disabled={rotating} onClick={handleRotateToken}>
                    <KeyRound aria-hidden="true" className="h-3.5 w-3.5" />
                    {rotating ? "Generating..." : "Rotate Token"}
                  </Button>
                </div>

                {rotatedToken && (
                  <div className="space-y-2">
                    <div className="flex items-center gap-2">
                      <code className="flex-1 truncate rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] px-3 py-2 font-mono">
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
                        onClick={() => copyText("Command", buildAgentSnippet(current.id, rotatedToken))}
                      >
                        <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                        Copy
                      </Button>
                    </div>
                    <pre className="max-h-44 overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] p-3 font-mono text-[11px] leading-relaxed">
                      {buildAgentSnippet(current.id, rotatedToken)}
                    </pre>
                  </div>
                )}
              </div>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
