# whatsMCP

An app that connects your own WhatsApp to Claude, ChatGPT and other AI apps. They can read, search and summarize your chats and prepare messages. **Nothing is sent until you approve it**, unless you switch that off.

Everything runs on your computer. There is no cloud service behind it.

## Install

Download the file for your system from [the latest release](https://github.com/Julien-Mutton/whatsMCP/releases/latest) and put it in a folder of your own, not a system folder, so it can update itself.

| System | File | First start |
|---|---|---|
| Windows | `whatsMCP-windows.exe` | Double-click. If Windows warns, choose **More info > Run anyway** |
| Mac | `whatsMCP-macos.zip` | Unzip, move to Applications, open. If the Mac refuses, go to **System Settings > Privacy & Security** and choose **Open Anyway** |
| Linux | `whatsMCP-linux-amd64` (or `-arm64`) | `chmod +x whatsMCP-linux-amd64 && ./whatsMCP-linux-amd64` |
| Android 8 or newer | `whatsMCP-android.apk` | Open the file and allow your browser to install apps. Allow the notification and unrestricted battery use, or Android stops the server |

The warnings appear because the app is not signed with a paid developer certificate.

The app opens a window and walks you through four steps: choose a password, sign in to Tailscale for a free permanent address, scan a QR code with WhatsApp, and connect your AI app with an illustrated guide. In **Settings** you can make it start with the computer, change the password, update, restart, and set up alerts on your phone. **Log** shows what went wrong.

If you do not want Tailscale, choose **Use ngrok instead** during the setup or in **Settings**. It needs a free ngrok account. ngrok decrypts the traffic on its servers, Tailscale does not. Its free plan allows 20,000 requests and 1 GB a month. Changing the service changes the address, so AI apps have to be connected again.

When WhatsApp disconnects for more than two minutes, gets unlinked, or the address stops working, a notification appears on the computer or phone that runs whatsMCP. The home screen then offers **Reconnect now** and **Link again**.

On Android the server runs on the phone itself. That works best on a spare phone that stays on the charger: some makers stop background apps anyway. If WhatsApp is on the same phone, link it with a typed code instead of the QR code. Updates are downloaded and installed by hand.

On a server without a screen, start it with `--background`. Then run it again with `--link` and open the printed address through `ssh -L 47321:127.0.0.1:47321 you@server`.

## What to know

- **It is not an official WhatsApp connection.** It links like WhatsApp Web, using [whatsmeow](https://github.com/tulir/whatsmeow). WhatsApp's terms do not allow that, and it can ban the number.
- **The computer has to be on.** AI apps cannot reach your messages while it is off or asleep.
- **What an AI app reads goes to its provider**, like anything else you type there.

## How sending is protected

Anyone can write you a message that tries to give orders to your AI, so the AI is not trusted to send:

- By default no tool sends. The AI gets a link to a draft; you log in there, see the exact text and recipient, and approve or reject.
- You can switch approval off under **Settings > Sending**. AI apps then send at once, in your name. Only messages with a link, address or number that someone sent you in a different chat still wait for you. A malicious message can trick an AI, so leave approval on unless you accept that risk.
- Drafts go only to chats you have already written in: one chat per draft, at most 20 per hour, gone after an hour.
- The page points out links and phone numbers, and says when one came from a different chat.
- You log in with a password or with a passkey (fingerprint, face or device PIN), which a fake website cannot steal.
- Changing the password, turning approval off or removing a passkey needs a confirmation: the current password, a passkey, or a one-time code sent to your own WhatsApp. The code only goes to the number whatsMCP was set up with, and AI apps cannot read it.
- AI apps log in with OAuth 2.1 and PKCE. Apps that whatsMCP does not know have to be allowed in the window first.

Not covered: an AI that controls your browser or computer could press Approve while you are logged in there, and a malicious message can still influence what an AI app does with its *other* tools.

## Your data

Messages, the WhatsApp session and the settings are in `%AppData%\whatsMCP` (Windows), `~/Library/Application Support/whatsMCP` (Mac) or `~/.config/whatsMCP` (Linux). On Android they are in the app's private storage and are deleted with the app. The folder gives full access to your WhatsApp. To move to another computer, quit the app, copy the folder, and never run both copies.

## Develop

Go only: `go test ./...` and `go build`. The window is plain HTML, CSS and JavaScript in `ui/`. The Android app in `packaging/android` wraps the same program; GitHub builds it and tests it on a virtual phone. Push a tag such as `v1.2.0` to publish a version.
