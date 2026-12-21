# Atoe

Atoe is a kid-friendly Windows desktop app for building, playing, and sharing web/3D games by typing or speaking (Dutch, Russian, Ukrainian, or English).

## Download & Run (Windows x64)

1. Download **`Atoe-Windows-x64.zip`** from the [latest GitHub release](https://github.com/mihasic/atoe-harness/releases/latest).
2. Extract **`Atoe.exe`** and double-click it—no admin rights required. On first run it unpacks its bundled Node.js + npm runtime automatically.
3. Open **Settings** to add your OpenRouter API key (and optionally connect your GitHub account for one-click publishing to GitHub Pages).

## Features

- **Two-screen kid-friendly UI**: Pick or create a game on the Home screen, then focus on that one game in a full-screen chat with keyboard-only navigation.
- **Voice & multilingual**: Speak in Russian, Dutch, Ukrainian, or English (Whisper Large V3), review/edit in the chat box, and press Enter to send.
- **Autonomous coding agent**: Powered by `deepseek/deepseek-v4.1-flash` with `typesafe/jev-latest` routing/gating and `openrouter/auto` translation—edits files, runs `npm`, clones GitHub repos, and auto-rebuilds before **Play**.
- **Automatic Git history & memory**: Each game workspace is a Git repository with auto-commits after every change, persisted chat history, and background auto-compaction.
- **Auto-updates**: Periodically checks GitHub Releases (and has an icon button to check on demand).

## Paused tasks

Atoe shows when the task last reported progress. After a pause of two hours or more, or if the app closed during a request, open the game and choose **Continue** or **Stop here**. Continue asks Atoe to inspect the saved files and finish the original request. Stop here leaves saved edits in place. Atoe does not keep the laptop awake or change screen-time limits.

## Development

```bash
go test ./...
GOOS=windows GOARCH=amd64 go build -o Atoe.exe .
```

Run the live headless translation eval:

```bash
OPENROUTER_API_KEY=sk-or-... go test -v -timeout 5m -run TestEvalPoepsikRussian ./...
```
