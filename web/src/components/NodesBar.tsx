import { useState } from "react";
import { Copy, Plus, Server, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { copyToClipboard } from "../lib/utils";
import type { NodeSummary } from "../types";
import { Button } from "./ui/Button";
import { Dialog, DialogContent } from "./ui/Dialog";
import { Input } from "./ui/Input";
import { Select } from "./ui/Select";

interface Props {
  nodes: NodeSummary[];
  selectedNode: string;
  onSelectNode: (id: string) => void;
  onNodesChanged: () => void;
}

export function NodesBar({ nodes, selectedNode, onSelectNode, onNodesChanged }: Props) {
  const [addOpen, setAddOpen] = useState(false);
  const [nodeId, setNodeId] = useState("");
  const [nodeName, setNodeName] = useState("");
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<{ id: string; name: string; token: string } | null>(null);
  const [deleting, setDeleting] = useState(false);

  const current = nodes.find((n) => n.id === selectedNode);
  const isRemote = Boolean(current && !current.is_local);

  const resetDialog = () => {
    setAddOpen(false);
    setNodeId("");
    setNodeName("");
    setCreated(null);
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
      onNodesChanged();
      toast.success(`Node "${body.id}" created. Copy the token now.`);
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setCreating(false);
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

  const hubOrigin = window.location.origin;
  const installSnippet = created
    ? `cat <<'EOF' > /etc/lantern-agent.env
LANTERN_MODE=agent
LANTERN_HUB_URL=${hubOrigin}
LANTERN_NODE_ID=${created.id}
LANTERN_NODE_TOKEN=${created.token}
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

systemctl daemon-reload && systemctl enable --now lantern-agent`
    : "";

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

      <Dialog open={addOpen} onOpenChange={(open) => !open && resetDialog()}>
        <DialogContent title={created ? `Agent Setup: ${created.name}` : "Register Remote Node"} className="max-w-lg">
          {!created ? (
            <form onSubmit={handleCreate} className="space-y-4 p-4">
              <label className="block text-xs">
                <span className="mb-1 block font-medium text-[var(--fg-muted)]">Node ID (lowercase, letters/numbers/hyphens)</span>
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
                <Button variant="secondary" size="sm" onClick={resetDialog}>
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
                Save this token now. It is stored hashed on the Hub and will not be shown again.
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
                  <Button variant="ghost" size="sm" onClick={() => copyText("Command", installSnippet)}>
                    <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                    Copy
                  </Button>
                </div>
                <pre className="max-h-48 overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] p-3 font-mono text-[11px] leading-relaxed">
                  {installSnippet}
                </pre>
              </div>
              <div className="flex justify-end">
                <Button variant="primary" size="sm" onClick={resetDialog}>
                  Done
                </Button>
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
