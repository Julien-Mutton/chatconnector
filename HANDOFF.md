# Handoff — 2026-12-30

Read `README.md` for what this is and how to install it. This file holds only what is not written there. Delete it once the server is deployed.

## Where it stands

- Code complete; CI runs the tests, builds the image and restarts the container.
- Proven with a real WhatsApp Business number: linking by typed code (the QR page was added later and has not been scanned with a phone yet), history sync (13,500+ messages from 125 chats in the first minutes), recovery after a kill.
- Proven over a public HTTPS tunnel with a script that uses ChatGPT's callback address: registration, login, token, tool list and `status`.
- **Not proven:** a draft approved and delivered to a real chat; a connection made from the real ChatGPT or Claude apps; the Tailscale container.

## The trial on Julien's desktop

Runs without Docker, as user services that end on reboot or logout:

- `whatsmcp-test`: the server. Settings and password in `~/.local/share/whatsmcp-test/env`, messages in `data/` beside it.
- `whatsmcp-tunnel`: a Cloudflare quick tunnel. Its address changes on every start; the current one is `PUBLIC_URL` in that `env` file. After a tunnel restart, copy the new address there and restart `whatsmcp-test`. A new address can take a minute or more to work everywhere.

Stop both: `systemctl --user stop whatsmcp-tunnel whatsmcp-test`

The other computer does not need this data: it reaches the trial through the public address. Never run two servers on a copy of the same `data/`; WhatsApp disconnects one of them.

## Decisions already made

- Sending only through the approval page. A "yes" typed in chat was rejected: the server cannot tell it from an injected one.
- Password login for now, no passkey. No vector database: full-text search first.
- No Claude attribution in commits.

## Next

1. Connect ChatGPT (OpenAI documents custom MCP for Business, Enterprise and Edu) or Claude to `PUBLIC_URL/mcp`.
2. Draft a message to a friend, approve it, confirm it arrives once.
3. Deploy on the real server with the README, link the phone there, then stop the trial, remove its linked device on the phone and delete its folder.

## Open

- Should the repository become public? It is private. Making it public also publishes the commit email.
