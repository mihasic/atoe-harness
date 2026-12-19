# Atoe

[Download Windows x64](https://github.com/mihasic/atoe-harness/releases/latest/download/Atoe-Windows-x64.zip) · [Functional specification](docs/functional-specification.md) · [Game creation and memory](docs/game-creation-and-memory.md) · [Acceptance scenarios](docs/acceptance-scenarios.md) · [Releases](docs/releases.md) · [MIT license](LICENSE)

A native Go game studio using AppKit and AudioToolbox on macOS, Win32 and WinMM on Windows. The default browser runs the game. No installed Node, webview, Git, compiler or local model is required on the child's PC.

## Try it

1. On Mac open `release/Atoe.app`. On Windows extract `release/Atoe-Windows-x64.zip` to a user-writable folder and launch the unsigned Atoe.exe. Tap **+ New game** to open an automatically named project. Each game starts as a separate copy of the racer. **Exit** returns to the large project buttons. More than four games adds paging. Chat shows recent requests and feedback in memory for each project until you quit.
2. Select **Play**. Tap Play or use Space or Enter to start and retry. Steer with ←/A and →/D, a horizontal two-finger touchpad swipe or the on-screen arrows. Hold ↑/W to accelerate or ↓/S to brake. Physical key locations work across keyboard layouts. Requires WebGL 2. Play works offline. Each launch serves a snapshot and replaces the previous local server. Press Play again after editing.
3. Create a dedicated low-limit key at [OpenRouter](https://openrouter.ai/settings/keys). Tap **Settings**. Enter it in the masked OpenRouter key field and choose **Save key**. This stores it in macOS Keychain or Windows Credential Manager for the current user. The field clears. Saving replaces the previous key. **Forget key** deletes the local copy. Revoke compromised keys separately on OpenRouter. The macOS build uses an ad hoc signature and Keychain may prompt after a rebuild.
4. Type an idea in Russian, Dutch, Ukrainian or English, or press **Talk**. Cancel discards audio without sending it. Stop & send sends the recording immediately, and a 20-second timer sends it automatically. Check the English translation before choosing **Make it!**. Try “Сделай корабль groen, and go faster”. Change player, sky and obstacle colors, ship/ball/cube shape, speed, lane count or obstacle spacing. Undo restores up to 20 changes. Mac projects live in `~/Library/Application Support/Atoe/games.json`. Windows projects live in `%APPDATA%\Atoe\games.json`.

## GitHub setup

In Settings, choose **Connect GitHub** with an empty client ID to open GitHub OAuth app registration. An adult can register Atoe once, using a homepage they control, an authorization callback URL such as `http://127.0.0.1/callback` (unused in device flow), and **Enable Device Flow**. Use the same public client ID on both computers. Never paste a client secret.

Enter the client ID and choose **Connect GitHub**. Check the browser is on github.com/login/device, enter the short code shown in Atoe and approve only the expected app. Stay on Settings until connected. **Back** cancels a pending login. The token is stored separately in the OS vault. Initial sign-in requests identity. Publishing needs additional access. **Disconnect** removes the local token. Revoke authorization separately in [GitHub settings](https://github.com/settings/applications). Settings are hidden from the main screen but have no PIN.

## Publishing a game

Use a dedicated GitHub account with its default branch set to `main`. See [GitHub account terms](https://docs.github.com/en/site-policy/github-terms/github-terms-of-service#b-account-terms) for human registration and age requirements. If the child is ineligible, use a parent-operated account or keep games local.

Only an open project has **Publish**. The first attempt offers a separate GitHub authorization for `repo` and `workflow`. These scopes can reach private repositories. GitHub requires [repo for Pages administration](https://docs.github.com/en/rest/pages/pages). Return from Settings and tap **Publish** again after authorization. Confirm the public account and destination. The confirmation is not a parental lock.

Atoe creates a public repository with a random name, initializes main with the Three.js license and enables workflow-based Pages. It uses GitHub's Git Data API to create commits and advance main without force. It checks the stored repository ID, visibility, default branch and last published commit before further updates. External changes stop publishing. The upload includes only the built-in game files, validated current settings, license and [Pages workflow](pages.yml). Only the site directory is deployed. The account name and repository history are public. Check the Actions run for deployment success. A failed operation may leave an initialized public repository. Closing the app does not undo a push.

## Simple choices

Atoe [chooses defaults](guidance/choices.md) using the current game and relevant memory. If two outcomes would change the goal, the model can request one question about a supported setting. The app supplies short wording and two large buttons. Tap either answer, let **You pick!** take the recommended first option, or **Skip** to leave the game unchanged. No follow-up call is needed. **Talk** starts a fresh request and **Exit** dismisses the question. Answering is undoable. Questions cannot request credentials, publication or arbitrary actions.

## Local memory

Atoe creates a private memory directory alongside games.json in `~/Library/Application Support/Atoe/memory` on macOS and `%APPDATA%\Atoe\memory` on Windows. The same OS account shares memory across its projects on one device. The files are local JSON, without cloud sync.

- `shared.json` holds explicit game preferences and fictional character traits plus patterns repeated across games. Try “Remember that my favorite color is green” or “Forget my favorite color”. Use **Make it!** to submit. A request to forget an explicit preference does not erase choices in games.
- `projects/0001.json` and subsequent numbered files summarize each game's customizations and previous settings. They are regenerated from saved games at startup. The order follows the append-only project library.
- The [review prompt](guidance/memory.md) asks for suggestions within the existing edit request. A local worker checks the controlled vocabulary in [memory.go](memory.go), updates project summaries on save and exit, and recomputes shared patterns. Each game gets one vote. A repeated value requires at least two games and a majority of non-default choices for that setting. Undo updates those counts. The worker drains on shutdown.
- Only validated shared hints and the active project's summary go to the edit model. No raw session archive is written. Memory files, project names and credentials are excluded from the game's published files. Close Atoe before editing the files. To reset explicit preferences, move shared.json out of the folder while the app is closed. Patterns will be recomputed. Invalid shared data disables memory writes until repaired and restarted.

The built-in [Poepsik character guide](guidance/poepsik.md) stays independent of learned preferences. The [home screen art](branding/poepsik.png) comes from poepsik-site under the [site license](branding/POEPSIK-LICENSE.txt). Run `make icons` on macOS to regenerate the checked-in Mac and Windows icon resources after changing the PNG.

## Child-friendly editing

Both speech translation and game editing use the [child safety rules](guidance/child-safety.md). The app also removes common strong swear words and rejects certain explicit terms locally in typed input and returned translations. Audio still goes to the speech provider before text filtering. These safeguards cannot catch every expression, spelling or context. Keep use supervised.

## Model guidance

The embedded [harness prompt](guidance/harness.md), [game design](guidance/game-design.md), [Three.js](guidance/threejs.md) and [publication rules](guidance/publication.md) accompany each game edit. Rebuild to change them. The current model can only return settings. The native publisher independently restricts files, branch and destination.

## Privacy and scope

Audio goes to OpenRouter and the `~google/gemini-flash-latest` alias for translation. Text and current settings go via OpenRouter to GLM-5.3 Flash. Check provider terms, child eligibility, consent, data retention and spending limits before enabling this. Use synthetic examples for initial tests. Do not speak or type private details. Recordings and ideas are transient. The key stays out of project files. OS storage cannot protect against all code running as the same user. This build is for supervised testing only.

This version supports publishing the configured racer. Arbitrary code generation, Pi workers and autonomous coding agents are future work. Validated game state and bounded memory hints supply the editing context. The preview serves an explicit file list on loopback with a random URL. The browser never needs the key.

## Build and test

From a POSIX shell with Go 1.27.5, run

```sh
go test ./...
node --test controls.test.mjs
make mac       # requires macOS and Xcode command line tools
make portable  # Windows x64 with Node
make windows   # standalone Windows executable
```

The Windows ZIP includes checksum-verified Node 26.15.1 LTS at `runtime/node.exe` with its license. It needs no admin rights or PATH changes. Only the runtime is included. No npm or build worker is active yet. SPA previews support HTML navigation to extensionless routes with a per-launch base URL. Missing files return 404.

Set TEST_CHROME to a Chrome executable for the optional headless canvas smoke test. Provider tests use fake responses. Three.js 0.187.0 modules are vendored from npm under the [MIT license](game/THREE-LICENSE.txt). Include this license with distributions.

## Development plan

1. **Validate on the target PC.** Measure cold start, idle private working set and CPU, browser frame times, and memory after 30 edits. Initial targets are under 40 MiB idle for the client and 30 fps in the game. Test Windows scaling, microphone denial, mixed-language recognition, offline recovery and undo. Add localized controls,  a parent-controlled cloud switch. Consider a parent-run inference broker with a hard spend cap.
2. **Support more games.** Use Neon Slalom as a reference for offline packaging and Poepsik Stars for separating simulation and rendering. Add game templates, deterministic simulation tests and a thumbnail selector. Save each working revision separately. Export only game assets and normalized settings into a clean directory.
3. **Add coding tasks.** Run Pi as an on-demand worker on a separate machine to keep the PC light. Give it only a project snapshot and a scoped inference proxy. Keep credentials and publishing outside the worker. Use a short task per edit, compact completed work into a structured project summary, and clear the task on switch. Delegate tests to an isolated reviewer. Limit retries and cost. Build and test generated code without network or host access before previewing it on a separate origin. Keep the last passing version for rollback.
4. **Verify live publishing.** Use a dedicated test account and a reviewed public sample. Verify the initial deployment and subsequent updates, then consider a GitHub App with narrow installation permissions. Add a parent-controlled publishing lock before unsupervised use.
