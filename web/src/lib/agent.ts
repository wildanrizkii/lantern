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
