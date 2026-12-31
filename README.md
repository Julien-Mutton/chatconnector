# whatsMCP

A self-hosted MCP server that lets Claude, ChatGPT and other AI apps read, search and summarize your WhatsApp, and prepare messages that only you can send.

- **Reading:** messages are stored in a local SQLite database with full-text search. Media is recorded as `[image]`, `[audio]` and so on, plus its caption.
- **Sending:** the AI can only create a draft. It gets a link; you log in there, see the exact text and recipient, and approve or reject.
- **Login:** OAuth 2.1 with PKCE, as Claude and ChatGPT require, behind one password.

It links to WhatsApp or WhatsApp Business as a linked device, using [whatsmeow](https://github.com/tulir/whatsmeow). That is not an official API: it is against WhatsApp's terms, and WhatsApp can ban the number.

## Install

You need a server with Docker (about 2 GB of memory for the build) and a free [Tailscale](https://tailscale.com) account. No domain and no open ports.

1. In the [Tailscale admin console](https://login.tailscale.com/admin):
   - **DNS**: enable MagicDNS and HTTPS certificates. Note your tailnet name (`something.ts.net`).
   - **Access controls**: allow Funnel by adding `"nodeAttrs": [{"target": ["autogroup:member"], "attr": ["funnel"]}]` if it is not there.
   - **Settings > Keys**: generate an auth key.
2. On the server:
   ```sh
   git clone <this repository> whatsmcp && cd whatsmcp
   cp .env.example .env   # fill it in; every value is explained there
   docker compose up -d --build
   ```
3. In the Tailscale console, open the `whatsmcp` machine and choose **Disable key expiry**. Without this the address stops working after about six months.
4. Open your `PUBLIC_URL`, log in, press **Show QR code** and scan it with WhatsApp > Linked devices > Link a device. If you cannot scan, the page also offers a code to type.

History arrives over the next minutes. WhatsApp decides how far back it goes.

## Connect your AI apps

The MCP address is `PUBLIC_URL` followed by `/mcp`.

| App | How |
|---|---|
| Claude (web, desktop, mobile) | Settings > Connectors > Add custom connector |
| Claude Code | `claude mcp add --transport http whatsapp https://…/mcp`, then `/mcp` to log in |
| ChatGPT | Add a custom MCP server on the web. OpenAI documents this for Business, Enterprise and Edu plans |
| Gemini CLI | Add `"whatsapp": {"httpUrl": "https://…/mcp"}` to `mcpServers` in `~/.gemini/settings.json`, then `/mcp auth whatsapp` |

Only the callback addresses of Claude, ChatGPT and apps on your own computer are accepted. To add another app, extend `redirectAllowed` in `oauth.go`.

## Sending rules

- Every message needs your click on the approval page. No tool can send.
- Drafts go only to chats you have already written in, one chat per draft, at most 20 per hour, and expire after one hour.
- The page points out links, addresses and phone numbers, and says when one was sent to you by someone in a different chat.
- Enter your password only on your own `PUBLIC_URL`.

What this does not cover: an AI that controls your browser could click Approve while you are logged in there (a login lasts 12 hours). A malicious message can also still influence what an AI app does with its *other* tools, such as email.

## When something breaks

Problems are shown on the start page, included in every answer to the AI, and pushed to your phone if `NTFY_URL` is set.

| Problem | What happens |
|---|---|
| Crash, reboot, network loss | Recovers alone. AI apps stay connected |
| WhatsApp down for 5 / 30 minutes | Alert / restart |
| WhatsApp unlinked the server | Alert. Link again on the start page |
| Less than 1 GB of disk left | Alert |
| Public address unreachable | Alert. `docker compose logs tailscale` |
| Whole server down | Needs `PING_URL`; healthchecks.io alerts you |

## Maintain

Update: `git pull && docker compose up -d --build`

Back up (the archive gives full access to your WhatsApp; store it safely):

```sh
docker compose stop
docker run --rm -v whatsmcp_data:/data -v whatsmcp_tailscale:/tailscale -v "$PWD":/out alpine tar czf /out/backup.tar.gz /data /tailscale
docker compose start
```

Restore on a new server before the first start, with the old server switched off: run the same `docker run` with `tar xzf /out/backup.tar.gz -C /`.

Changing `PASSWORD` and running `docker compose up -d` logs out every AI app and browser.
