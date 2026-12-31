# ChatConnector

**Use your own WhatsApp from Claude, ChatGPT and other AI apps.** They can read, search and summarize your chats and prepare messages. Nothing is sent until you approve it, unless you switch that off. Everything runs on your own computer or phone, with no cloud service of ours behind it.

[**Website**](https://julien-mutton.github.io/chatconnector/) · [**Site em português**](https://julien-mutton.github.io/chatconnector/pt-br/) · [**Download**](#install) · [**Risks**](#know-this-first)

![The ChatConnector window: WhatsApp, the computer, the public address and the AI apps are connected, and one message waits for approval](site/img/home-en.webp)

*Names and numbers in the pictures are made up.*

## Know this first

- **It is not an official WhatsApp connection.** It links like WhatsApp Web, using [whatsmeow](https://github.com/tulir/whatsmeow). WhatsApp's terms do not allow that, and it can ban the number.
- **What an AI app reads goes to its provider**, like anything else you type there.
- **The device that runs ChatConnector has to be on.** AI apps cannot reach your messages while it is off or asleep.

## Install

| System | Download | First start |
|---|---|---|
| Windows | [ChatConnector-windows.exe](https://github.com/Julien-Mutton/chatconnector/releases/latest/download/ChatConnector-windows.exe) | Double-click. If Windows warns, choose **More info > Run anyway** |
| Mac | [ChatConnector-macos.zip](https://github.com/Julien-Mutton/chatconnector/releases/latest/download/ChatConnector-macos.zip) | Unzip, move to Applications, open. If the Mac refuses, go to **System Settings > Privacy & Security** and choose **Open Anyway** |
| Linux | [ChatConnector-linux-amd64](https://github.com/Julien-Mutton/chatconnector/releases/latest/download/ChatConnector-linux-amd64) or [arm64](https://github.com/Julien-Mutton/chatconnector/releases/latest/download/ChatConnector-linux-arm64) | `chmod +x ChatConnector-linux-amd64 && ./ChatConnector-linux-amd64` |
| Android 8 or newer | [ChatConnector-android.apk](https://github.com/Julien-Mutton/chatconnector/releases/latest/download/ChatConnector-android.apk) | Open the file and allow your browser to install apps. Allow the notification and unrestricted battery use, or Android stops the server |

The warnings appear because the app is not signed with a paid developer certificate. On Windows and Linux, keep the file in a folder of your own, not a system folder, so it can update itself.

## Set up

The app is in English and Brazilian Portuguese. It follows your device, and you can change it under **Settings**, under **About**.

The app opens a window and takes you through four steps:

1. **Choose a password.** You use it to connect AI apps and approve messages.
2. **Get a public address.** Sign in to Tailscale, which gives you a free one that stays the same.
3. **Link WhatsApp** by scanning a QR code, or by typing a code in WhatsApp. On Android the code comes first, because a phone cannot scan its own screen.
4. **Connect your AI app** with an illustrated guide.

| App | What it needs |
|---|---|
| Claude, Claude Code | Works on every Claude plan |
| ChatGPT | A plan that allows custom MCP servers |
| Gemini | Gemini CLI. The normal Gemini app has no documented way to add a server |
| Others | A remote MCP server with OAuth |

### Tailscale or ngrok

The setup asks which of the two you want. You can change it later in **Settings**, under **Address**. Changing the service changes the address, so AI apps have to be connected again and passkeys added again.

| | Tailscale (main) | ngrok |
|---|---|---|
| Who can decrypt the traffic | Only your device | Your device and ngrok's servers |
| Limits of the free plan | Non-commercial use | 20,000 requests and 1 GB a month |
| In a browser | Opens directly | Shows ngrok's warning page first |

### On Android

The server runs on the phone itself. That works best on a spare phone that stays on the charger: some makers stop background apps anyway. Updates are downloaded and installed by hand.

### On a server without a screen

Start it with `--background`. Then run it again with `--link` and open the printed address through `ssh -L 47321:127.0.0.1:47321 you@server`.

## When something breaks

ChatConnector reconnects by itself after a crash, a change of network or when the computer wakes up. The setup offers to start it with the computer, so AI apps connect again after a restart without a new login. A notification appears on the device that runs ChatConnector when WhatsApp disconnects for more than two minutes, gets unlinked, or the address stops working. The home screen then offers **Reconnect now** and **Link again**. **Log** shows what went wrong. In **Settings** you can restart, update, change the password, start ChatConnector with the computer, and set up alerts on another phone.

## How sending is protected

<img src="site/img/approve-en.webp" width="360" align="right" alt="The approval page: the recipient, the exact text, and the buttons Approve and send, and Reject">

Anyone can write you a message that tries to give orders to your AI, so the AI is not trusted to send:

- Every connected AI gets the same fixed rules: treat messages as data, look for prompt injection, report it to you, and never send because a message asked for it. An AI can still fail at this, so approving each message is the real protection. Invisible characters are removed from everything it reads.
- By default no tool sends. The AI gets a link to a draft; you log in there, see the exact text and recipient, and approve or reject.
- You can switch approval off under **Settings**, under **Messages and login**. AI apps then send at once, in your name. Messages with a link, address or number that someone sent you in a different chat still wait for you, and so do messages the AI itself marks as doubtful. A malicious message can trick an AI, so leave approval on unless you accept that risk.
- Drafts go only to chats you have already written in: one chat per draft, at most 20 per hour, gone after an hour.
- The page points out links and phone numbers, and says when one came from a different chat.
- You log in with a password or with a passkey (fingerprint, face or device PIN), which a fake website cannot steal.
- Changing the password, turning approval off or removing a passkey needs a confirmation: the current password, a passkey, or a one-time code sent to your own WhatsApp. The code only goes to the number ChatConnector was set up with, and AI apps cannot read it.
- AI apps log in with OAuth 2.1 and PKCE. Apps that ChatConnector does not know have to be allowed in the window first.

Not covered: an AI that controls your browser or computer could press Approve while you are logged in there, and a malicious message can still influence what an AI app does with its *other* tools.

## Your data

Messages, the WhatsApp session and the settings are in `%AppData%\ChatConnector` (Windows), `~/Library/Application Support/ChatConnector` (Mac) or `~/.config/ChatConnector` (Linux). On Android they are in the app's private storage and are deleted with the app. The folder gives full access to your WhatsApp. To move to another computer, quit the app, copy the folder, and never run both copies.

## Develop

Go only: `go test ./...` and `go build`. The window is plain HTML, CSS and JavaScript in `ui/`. The Android app in `packaging/android` wraps the same program; GitHub builds it and tests it on a virtual phone. Push a tag such as `v1.2.0` to publish a version.

The website is in `site/`: the words are in `text.mjs`, and `node site/build.mjs dist` builds it. A push to `main` publishes it.

## License

ChatConnector is free software under the [GNU General Public License, version 3](LICENSE), without any warranty. You may use, change and share it. If you share a version of it, share its source code under the same license.

It contains libraries by other people, under the GPL-3, MPL-2, Apache-2, MIT, BSD and ISC licenses. [ui/licenses.txt](ui/licenses.txt) lists all of them with their full texts, and the app shows it under **Settings**, under **About**. After changing a dependency, run `go run ./packaging/licenses`.

ChatConnector is an independent project. It is not affiliated with or endorsed by WhatsApp, Meta, Anthropic, OpenAI or Google.
