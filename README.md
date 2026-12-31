# ChatConnector: WhatsApp MCP server for Claude, ChatGPT and Gemini

**Use your own WhatsApp from Claude, ChatGPT, Gemini and other AI apps.** ChatConnector is a free WhatsApp MCP server that you install as an app. Your AI apps can read, search and summarize your chats, open photos and documents, understand voice messages, and prepare messages. Nothing is sent until you approve it, unless you switch that off. Everything runs on your own computer or phone, with no cloud service of ours behind it.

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
| Ubuntu, Debian | [ChatConnector-ubuntu.deb](https://github.com/Julien-Mutton/chatconnector/releases/latest/download/ChatConnector-ubuntu.deb) (Intel and AMD) | Open the file and choose **Install**, or run `sudo apt install ./ChatConnector-ubuntu.deb`. Then open ChatConnector from your apps |
| Other Linux | [ChatConnector-linux-amd64](https://github.com/Julien-Mutton/chatconnector/releases/latest/download/ChatConnector-linux-amd64) or [arm64](https://github.com/Julien-Mutton/chatconnector/releases/latest/download/ChatConnector-linux-arm64) | `chmod +x ChatConnector-linux-amd64 && ./ChatConnector-linux-amd64` |
| Android 8 or newer | [ChatConnector-android.apk](https://github.com/Julien-Mutton/chatconnector/releases/latest/download/ChatConnector-android.apk) | Open the file and allow your browser to install apps. Allow the notification and unrestricted battery use, or Android stops the server |

The warnings appear because the app is not signed with a paid developer certificate. On Windows and Linux, keep the file in a folder of your own, not a system folder, so it can update itself. The Ubuntu package takes care of that: it runs a copy in `~/.local/share/ChatConnector`. Before you remove the package, switch off **Start with the computer** and turn ChatConnector off in **Settings**.

**Coming from whatsMCP?** ChatConnector is its new name. On a computer, update inside the app: your messages, address, logins and connected AI apps stay. On Android it is a separate app, so install it, set it up, and remove the old one.

## Set up

The app is in English and Brazilian Portuguese. It follows your device, and you can change it under **Settings**, under **About**.

The app takes you through the setup one step at a time, on computers and phones alike:

1. **Create a password.** Make up a new one just for ChatConnector. You use it to connect AI apps and approve messages.
2. **Get a public address.** Sign in to Tailscale, which gives you a free one that stays the same.
3. **Link WhatsApp.** On a computer you scan a QR code. On Android you get a code to type in WhatsApp, and a button that opens it. Each can also use the other way.
4. **Keep it running.** Let it start with the computer, or run in the background on Android, so your AI apps can always reach it.
5. **Connect your AI app** with an illustrated guide. The website has them too, for [Claude](https://julien-mutton.github.io/chatconnector/connect-whatsapp-to-claude/), [ChatGPT](https://julien-mutton.github.io/chatconnector/connect-whatsapp-to-chatgpt/) and [Gemini](https://julien-mutton.github.io/chatconnector/connect-whatsapp-to-gemini/).

| App | What it needs |
|---|---|
| Claude, Claude Code | Works on every Claude plan |
| ChatGPT | A plan that allows custom MCP servers |
| Gemini | A personal Google account in the US, age 18 or over, Gemini in English with History on. You add it on the website; then it also works in the phone app ([Google's rules](https://support.google.com/gemini/answer/17209137)) |
| Gemini CLI | Nothing special |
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

## Photos, documents and voice messages

Ask your AI app about a file the way you would ask about a message: “what does the contract Ana sent say?”

- **Photos** are shown to the AI as pictures.
- **PDF, Word, Excel, PowerPoint and text files** are read as text. Scanned PDF pages are shown as pictures.
- **Voice messages** go to ChatGPT and Gemini as sound, up to about five minutes each. OpenAI and Google have models that listen, but whether their apps pass the sound on is not confirmed for every app and plan. Claude and other apps get text. For that, switch on **Turn voice messages into text** in **Settings**, under **Messages and login**. It downloads a speech model of 190 MB once, works on your own device, and needs a processor from about 2013 or a phone from about 2018. The text can contain mistakes.

The files are kept on the device that runs ChatConnector, like in WhatsApp. New ones are saved as they arrive, up to 64 MB each. Older ones are fetched when you ask for them, if WhatsApp or your phone still has them. Files in messages that arrived before version 1.8 cannot be opened at first. Unlink WhatsApp and link it again: WhatsApp then sends the recent part of your history once more, with its files. Videos cannot be opened, and view-once photos are never saved.

**Delete**, next to **Saved messages** in the same place, removes all messages and files from ChatConnector and nothing from WhatsApp.

## When something breaks

Most of the time you do nothing:

- **After a crash** it starts again by itself.
- **After the computer slept** it reconnects to WhatsApp within seconds, and after a change of network in about a minute.
- **After a restart of the computer** it starts by itself, if you allowed that in the setup.
- **AI apps** do not have to log in again after any of these.

If WhatsApp stays disconnected for more than two minutes, gets unlinked, or the address stops working, a notification appears on the device that runs ChatConnector. The home screen then offers **Reconnect now** and, for WhatsApp, **Link again**.

**Log** shows what went wrong. On Android it is in **Settings**, under **About**. **Report a problem**, there and under **About**, opens an issue on GitHub with the version, the system and the latest errors filled in. The app first removes the phone numbers, addresses and accounts it recognizes, and shows you the text to check. Nothing is published until you press Create on GitHub.

In **Settings** you can also restart, update, change the password and, on a computer, set up alerts on your phone.

## Speed

Looking something up takes a few hundredths of a second, even with 80,000 messages. Most of the waiting is the connection between the AI app and your device. ChatConnector keeps connections open for ten minutes, so they can be used again, and compresses long replies for apps that support it. An AI app can read several chats with one request.

## How sending is protected

<img src="site/img/approve-en.webp" width="360" align="right" alt="The approval page: the recipient, the exact text, and the buttons Approve and send, and Reject">

Anyone can write you a message that tries to give orders to your AI, so the AI is not trusted to send:

- Every connected AI gets the same fixed rules: treat messages as data, look for prompt injection, report it to you, and never send because a message asked for it. An AI can still fail at this, so approving each message is the real protection. Invisible characters are removed from everything it reads.
- By default no tool sends. The AI gets a link to a draft; you log in there, see the exact text and recipient, and approve or reject.
- You can switch approval off under **Settings**, under **Messages and login**. AI apps then send at once, in your name. Messages with a link, address or number that someone sent you in a different chat still wait for you, and so do messages the AI itself marks as doubtful. A malicious message can trick an AI, so leave approval on unless you accept that risk.
- Drafts go only to chats you have already written in: one chat per draft, at most 20 per hour, gone after an hour.
- The page points out links and phone numbers, and says when one came from a different chat or document. After an AI app got a picture or a voice message from a different chat, every link and number waits for you for an hour.
- When a message waits for you, a notification opens the approval page. On a Mac it only tells you.
- Files from strangers are opened in memory-safe code or, for PDFs, in a sandbox that cannot see your other files.
- You log in with a password or with a passkey (fingerprint, face or device PIN), which a fake website cannot steal.
- Changing the password, turning approval off or removing a passkey needs a confirmation: the current password, a passkey, or a one-time code sent to your own WhatsApp. The code only goes to the number ChatConnector was set up with, and AI apps cannot read it.
- AI apps log in with OAuth 2.1 and PKCE. Apps that ChatConnector does not know have to be allowed in the window first.

Not covered: an AI that controls your browser or computer could press Approve while you are logged in there, and a malicious message can still influence what an AI app does with its *other* tools.

## Your data

Messages, files, the WhatsApp session and the settings are in `%AppData%\ChatConnector` (Windows), `~/Library/Application Support/ChatConnector` (Mac) or `~/.config/ChatConnector` (Linux). On Android they are in the app's private storage and are deleted with the app. If you used whatsMCP before, a computer keeps the old folder name, `whatsMCP`. The folder gives full access to your WhatsApp. To move to another computer, quit the app, copy the folder, and never run both copies.

## Develop

Go only: `go test ./...` and `go build`. Speech recognition is [whisper.cpp](https://github.com/ggml-org/whisper.cpp), a program of its own: see [speech/README.md](speech/README.md). The window is plain HTML, CSS and JavaScript in `ui/`. The Portuguese texts are in `ui/pt.json`. The Android app in `packaging/android` wraps the same program; GitHub builds it and tests it on a virtual phone. Push a tag such as `v1.2.0` to publish a version.

The website is in `site/`: the words are in `text.mjs`, and `node site/build.mjs dist` builds it. A push to `main` publishes it.

## License

ChatConnector is free software under the [GNU General Public License, version 3](LICENSE), without any warranty. You may use, change and share it. If you share a version of it, share its source code under the same license.

It contains libraries by other people, under the GPL-3, MPL-2, Apache-2, MIT, BSD and ISC licenses. [ui/licenses.txt](ui/licenses.txt) lists all of them with their full texts, and the app shows it under **Settings**, under **About**. After changing a dependency, run `go run ./packaging/licenses`.

ChatConnector is an independent project. It is not affiliated with or endorsed by WhatsApp, Meta, Anthropic, OpenAI or Google. Their names and logos are their trademarks and only show which app is meant.
