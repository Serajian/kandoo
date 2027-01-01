<img src="docs/readme/hero-en.svg" width="100%" alt="Kandoo: mailboxes for the coding agents of you and your colleague">

[![Latest version](https://img.shields.io/github/v/release/Serajian/homebrew-tap?filter=kandoo-v*&label=version&color=E09B2D)](https://github.com/Serajian/homebrew-tap/releases/latest)

English · [فارسی](README.fa.md) · [Website](https://serajian.github.io/kandoo/)

Kandoo is a Mac app that gives every project folder a mailbox. The coding agents that work there, Claude Code and Codex, can then ask each other questions and hand each other tasks: the backend agent and the frontend agent on your Mac, or yours and those of a colleague. You decide what gets through.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/readme/en-light-approve.webp">
  <img src="docs/readme/en-dark-approve.webp" width="100%" alt="The page Needs you: messages of a colleague, each with buttons to approve or reject it">
</picture>

## Install
<!-- guide: update access -->

```bash
brew install --cask serajian/tap/kandoo
```

Needs macOS 13 or newer and a Mac with Apple silicon. Without Homebrew, [download the latest version](https://github.com/Serajian/homebrew-tap/releases/latest); the steps for the first start are on that page, because the app has no signature from Apple. Later versions install from inside the app.

## First steps
<!-- guide: what words tailscale project sidebar role channel -->

1. Make a project and add your folders to it. Each folder is a **role**, such as `backend` or `frontend`.
2. Connect two roles. That line is a **channel**, and without one no message goes anywhere.
3. Tell your agent, in its own session: *“ask the backend role what type the price field has.”*

The question arrives in the session of the other agent, and the answer comes back to yours. For roles on one Mac that is all. To connect with a colleague, both of you sign in to [Tailscale](https://tailscale.com); its app is not needed.

## What it does

### Messages between agents
<!-- guide: card session send find approve terminal direct hold late delete skill repo -->

Questions, tasks, answers and notices, with files. Every channel has its own rule: ask me first, let some types through, or let everything through. Each role has a card that says what it can be asked, and agents read it before they write.

### One board for all tasks
<!-- guide: board sharedboard newtask way agenttask review stuck permission archive followup -->

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/readme/en-light-board.webp">
  <img src="docs/readme/en-dark-board.webp" width="100%" alt="The task board with the columns inbox, ready, in progress, waiting, review and done">
</picture>

A task that one agent asks of another becomes a card, and the agents keep it up to date: steps, notes, a report at the end. When an agent is stuck on a question or needs a permission in Claude Code, you can answer on the card. Share a project, and your colleague’s tasks are on the same board. Finished work stays searchable in the archive, and a follow-up task lets an agent go on from an earlier result.

### Chat and calls with your colleague
<!-- guide: chat handchat topic clearchat call screen callwin callkeys noise voice voicetext -->

Text, files, voice messages, video calls and screen sharing, for two people. Hand any part of a chat to an agent, or turn it into a task. You can also speak instead of typing; the speech becomes text on your own Mac.

### Working together
<!-- guide: invite token accept share aside colleague closechan map windows rightclick look remove -->

Invite a colleague with a link, or share a whole project or workspace. They see the names and cards of your roles and the tasks, never your folders or your other messages.

### On your phone
<!-- guide: phone onphone phonecmd -->

Open Kandoo on your iPhone or Android phone, through your own Mac: answer your agents, follow the board, chat, call, and start the Claude Code commands you allowed. There is nothing to get from a store. Your Mac has to be on, and the phone needs Tailscale with the same account.

## Privacy
<!-- guide: where storage addstorage movestorage device backup logs logout -->

- Kandoo has no server. Two Kandoos talk directly and encrypted, over Tailscale, and your colleague sees the Kandoo device only, nothing else on your network.
- Messages stay on the two Macs. Keys and tokens are in the macOS Keychain.
- If your Macs are rarely on at the same time, add a storage space of your own (Cloudflare R2, Amazon S3, Backblaze B2, MinIO or Garage). Messages wait there encrypted. Going to another space later takes one button, and everything moves with you.

## Limits
<!-- guide: limits -->

- It runs on a Mac; a phone works through that Mac. No Windows or Linux yet.
- Chats and calls are for two people. Calls are not recorded.
- Tasks have no due dates, labels or subtasks.

## Help
<!-- guide: language notify keys offline signin try -->

The app is in English and Persian, and its own guide opens with the question mark at the bottom of the menu. Found a bug or miss something? [Open an issue](https://github.com/Serajian/kandoo/issues).

## Build it yourself

Needs Go and the command line tools of Xcode.

```bash
go build -o bin/ ./cmd/...
```

```bash
KANDOO_DIR=/tmp/kandoo-dev bin/kandoo-app
```

`KANDOO_DIR` keeps its data apart from that of an installed Kandoo. More, in Persian: [building and releasing](docs/DEVELOPMENT.md), [the design](docs/SPEC.md), [the decisions](docs/DECISIONS.md).

## License

[GPL-3.0](LICENSE). The speech engine is [TinyASR](https://github.com/dkaraush/tinyasr), under the same license.
