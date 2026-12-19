# Atoe · Functional specification

Atoe is a desktop game studio for a child who can explain an idea more easily than type it. A child should be able to open a project, say what should happen, try the result in a normal browser and undo a mistake. An adult handles account setup and supervises public sharing.

Use this document to design the screens and workflows. Read [Game creation and memory](game-creation-and-memory.md) for the decisions behind them and [Acceptance scenarios](acceptance-scenarios.md) to check a build. The [operator guide](../README.md) covers installation and configuration.

## 1. Scope and release boundaries

**Baseline** describes the current prototype's intended behavior. **Target** adds the capabilities needed to fulfill the broader product goal. **Proposed** marks design decisions still open for review. A feature in the baseline is not a claim that it has been tested on every device or against a live provider.

| Capability | Baseline | Target |
|---|---|---|
| Create | One tap creates an independent copy of a playable Three.js racer | Describe any supported original browser game, starting with a playable first version |
| Change | Edit seven validated game settings by voice or text | Add mechanics, characters, scenes, sound and levels while preserving prior work |
| Assistance | Decide routine details, occasionally offer two answers | Manage coding, review, testing, retries and context automatically |
| Continuity | Local saves, undo, bounded chat and shared preferences | Compact project design and test history for longer development sessions |
| Share | Confirm a public GitHub commit and Pages workflow for the bundled racer | Publish reviewed generated apps, report deployment success and offer a verified link |
| Supervision | Settings are separate but accessible. An adult supervises use | Parent-controlled cloud access, spend limits and publishing authorization |

### People and devices

- **Child creator.** Needs no knowledge of prompts, sessions, tokens, file paths, Git, builds or deployment. Typing is optional during regular game creation.
- **Adult operator.** Chooses whether to enable the cloud, sets a limited provider key, connects an eligible GitHub account, reviews public content and can remove local access. These are responsibilities, not separate authenticated roles in the baseline.
- **Public player.** Opens a shared game URL without installing Atoe, signing in or providing an API key.
- **Device.** Prioritize a low-spec Windows x64 PC running as a standard user. Provide equivalent native controls on macOS, with Apple Silicon as the current test platform. Support touchscreen, touchpad and keyboard. No dedicated mouse, administrator rights, system-wide runtime installation or permanent background build process should be needed.
- **Language.** Expect Russian, Dutch, Ukrainian and English in the same sentence. The baseline interface and translated draft are English. Localized UI and spoken replies are separate future decisions.

## 2. A complete first visit

1. An adult opens **Settings**, saves a dedicated OpenRouter key and chooses **Back**. GitHub is optional for creating and playing.
2. The child taps **+ New game**. Atoe saves and opens **Star Sprint** immediately. A second new game gets a different friendly name.
3. The child taps **Talk**, says “Сделай корабль groen, and go faster” and taps **Stop & send**.
4. The child sees an editable draft such as “Make the ship green and go faster.” The ship has not changed yet. The child can dictate again, edit the draft or tap **Make it!**.
5. Atoe changes the player color and increases speed slightly, keeps the rest, saves once and offers **Play**. Both changes form one undo step.
6. **Play** opens a snapshot in the default browser. After testing, the child returns to Atoe and can change it again or tap **Undo**. **Exit** returns to the picker. Reopening the game restores the saved version.
7. Only if the family chooses to share, the adult connects GitHub and reviews the **Publish** confirmation. Saving and playing never create a repository.

For the target product, step 2 opens a named workspace that asks “What shall we make?” The child can describe a new game or start with a playable example. See the [creation workflow](game-creation-and-memory.md#2-creating-a-game-from-an-idea).

## 3. Screens and navigation

![Poepsik, the Atoe mascot, waving and holding a controller](../branding/poepsik.png)

Use the original Poepsik artwork from poepsik-site for the application icon and home screen. Retain the [artwork license](../branding/POEPSIK-LICENSE.txt). Game content and studio branding are independent.

| State | Visible actions and information | Transition |
|---|---|---|
| Empty home | **My games**, large waving mascot, **+ New game**, **Settings** | No game selected. No editing or publishing actions |
| Home with games | Smaller mascot, **+ New game**, up to four large named tiles in two columns, necessary page arrows, **Settings** | Open a tile directly. Preserve creation order. Show only valid page directions |
| Open project | **Exit**, game name, scrollable chat, prominent **Talk**, **Play**, status, optional text entry, **Undo**, **Make it!**, **Publish**, **Settings** | Exactly one active project. Disable Undo without a previous version |
| Recording | **Stop & send**, **Cancel**, listening message with the automatic send limit | Cancel discards. Stop or timeout sends once |
| Translating or editing | Short progress message such as “Making your change…” | Lock conflicting actions. Ignore double taps. Restore controls after success or failure |
| Choice | Chat, one short question, two large answers, **You pick!**, **Skip**, **Talk**, **Play**, **Exit**, **Settings** | Hide editing, Undo and Publish until resolved. Play uses the unchanged game |
| Settings | Masked OpenRouter entry, **Save key**, **Forget key**, GitHub connection controls, status, **Back** | Return to the originating screen. Preserve the active project and pending question |
| Public confirmation | Account, public destination, branch, consequences and a way to cancel | Cancel leaves the game local. Explicit confirmation starts publishing |

### Interaction rules

- Give the microphone and the next useful action visual priority. Use readable labels with icons, large separated hit areas, clear disabled states and visible feedback. Keep all essential actions available without hover, right-click or drag precision.
- Use one short instruction at a time. Explain what the child can do next. Keep errors, provider names and setup details out of the conversation when a friendly message suffices.
- **Exit** leaves the workspace, clears an unsubmitted draft and pending question, and returns to the page containing this game. It does not delete the game or close Atoe. The app always starts at home.
- A session is the time spent working on one project. The child never needs to start, name, compact or clear a model session. Reopening the same project in the same app run can restore its recent chat.
- **Proposed accessibility criteria.** Aim for at least 48 × 48 logical pixels per tap target, larger primary actions, visible keyboard focus and readable controls at 125% and 150% display scaling. Test compact laptop screens before fixing window dimensions.

## 4. Dictation and editing

**Talk** starts a single recording after access is available. If the OS asks for permission, explain how to resume. Never listen in the background. Show the 20-second automatic send limit before timeout. **Cancel** must discard the current buffer without a cloud request. Very short, accidental recordings should return to ready.

The speech service turns code-switched audio into one concise English game request, preserving negation, numbers, invented names, jokes and remember/forget intent. Display the draft for review. **Stop & send** sends audio to the speech provider. **Make it!** submits the reviewed text for game editing. These are separate decisions. Typing goes straight to the same draft. Limit the submitted idea to 800 characters and invite a shorter idea when necessary.

A submitted idea has one of five outcomes.

| Outcome | What the child experiences | Durable effect |
|---|---|---|
| Valid change | A brief success message, then Play or Undo | One new revision, even if several settings changed |
| Useful ambiguity | One two-option question | Nothing until an answer is selected |
| Memory only | Confirmation that a preference was saved or forgotten | Update validated memory without consuming an undo step |
| Unsupported, unclear or unsafe | A safe suggestion or invitation to try again | Leave the playable version unchanged |
| Service, validation or save failure | Retry guidance with no raw provider output | Retain the last successfully saved game |

A valid edit may also carry a supported memory update. Report memory failure separately if the game itself saved. An invalid or unanswered question must never save an edit or a memory suggestion.

## 5. Projects and recovery

- Generate unique, neutral, easy-to-recognize names without a mandatory naming dialog. For example, Star Sprint, Moon Dash and Rocket Rush. Copies must have independent histories and publication destinations.
- Save on creation, accepted edit, choice or undo. Keep the current version and up to 20 previous versions. **Undo** steps back locally. There is no baseline redo. Publishing a previous state requires a new confirmed publish.
- Preserve the prior readable library on a failed write. A damaged library should produce an adult-facing recovery message without replacing it with an empty library. A new installation with no saved library starts normally.
- Without internet or accounts, allow browsing, new starter projects, playing existing games and undo. Speech translation and AI changes require configured cloud access. GitHub is needed only for sharing.
- Project rename, deletion, import, cloud synchronization, simultaneous editing on multiple devices and private repository publishing are outside the baseline.

## 6. Adult setup and information boundaries

| Setting | Required behavior |
|---|---|
| OpenRouter | Mask the entry. Save or replace it for this OS user, then clear the field. Validate format locally. Saving does not establish that the account has credits. Forget key removes local access |
| GitHub first setup | Provide a browser registration shortcut if the public OAuth client ID is missing. An adult registers the app with device flow enabled once. Never request a client secret or a GitHub password |
| Connect GitHub | Display a short code and launch the official device login page. Wait for approval, cancellation or expiry. Back cancels the pending login. Late results must not restore a cancelled connection |
| Disconnect | Remove the local login. Explain that remote authorization, repositories and published games remain until managed on GitHub |
| Permissions | Ask separately for publishing access. Explain the scope before consent. Cancelling leaves local work intact |

Use an eligible human-created account. An adult can publish from their own account when the child cannot have one. Never automate personal account signup. The [setup guide](../README.md#github-setup) describes the initial registration.

| Information | Where it may go |
|---|---|
| Recording | Temporary app memory, then the speech provider on send or timeout. No recording archive |
| Reviewed request | Active chat and cloud editing request. Keep chat transient and separate from published content |
| Saved game and approved hints | Local project storage. Relevant validated settings and hints can accompany a model request |
| Credentials | OS credential storage and the corresponding service's authenticated requests. Exclude from prompts, previews, logs, project files and generated code |
| Public snapshot | Selected game files, assets approved for redistribution, required licenses, neutral commit metadata and the trusted deployment workflow |

Baseline storage uses macOS Keychain or Windows Credential Manager. This is a supervised prototype. Hiding Settings does not authenticate an adult. Before unsupervised use, provide an adult-controlled cloud switch, spending controls and a separate publishing lock. An adult should review service terms, voice processing and account eligibility.

## 7. Publishing contract

**Publish** is a deliberate action within an open project. Model output, dictation, saving, playing and project exit cannot authorize it.

1. Check account identity and authorization. Ordinary sign-in requests identity. The baseline Pages flow asks separately for `repo` and `workflow`, which can include private repositories. Recommend a dedicated account. After granting access, return to the game and tap Publish again.
2. Show the public owner, neutral repository name, `main` branch and a warning that the account, game, source and history can be public. Allow cancellation before any remote write.
3. Prepare a clean snapshot. Include only approved public files. Reject missing or suspicious content. Never copy a project folder wholesale. Exclude keys, recordings, transcripts, memory, hidden local configuration, logs, local paths and the studio's own files.
4. On first publish create a separate public repository with a random neutral name. The baseline expects the account's default branch to be `main`. Record the repository identity and last published revision locally. Initialize the license, enable Pages via Actions and commit the game.
5. On later publishes verify the connected owner, repository identity, public visibility, default branch and unchanged last known head. Stop if unexpected changes appear. Never force-push, rewrite history or create additional branches.
6. Push to `main`. A harness-owned [GitHub Actions workflow](../pages.yml) deploys only the static game directory to GitHub Pages. No `gh-pages` branch is needed. The game must work below the repository subpath.
7. Distinguish a successful push from a live site. The baseline shows the expected URL and offers to open Actions. The target checks deployment status and exposes **Open published game** only after success.

**Recovery.** A failure after repository creation can leave a public repository or initial commit. Keep the saved link and checkpoints. Never silently create a replacement repository, discard remote edits or claim the site is live. A deployment failure must leave local Play and Undo usable. For generated projects, fail closed if the public snapshot cannot be verified.

## 8. Delivery and validation

The Mac app and portable Windows package should provide the same child-facing behavior. Keep the native client lightweight. Run the 3D game in the system browser and start additional tools only for active tasks. The Windows package includes a portable Node runtime for future work. The baseline does not run an autonomous coding worker.

**Proposed performance targets** are under 40 MiB idle private working set for the desktop client and at least 30 fps for the starter on the intended PC. Measure the browser and any workers separately. These are goals, not benchmark results.

Use the [acceptance scenarios](acceptance-scenarios.md) for sign-off. The most important outstanding evidence is a real Windows touchscreen run, mixed-language speech quality, live credentials and an authorized end-to-end public deployment.
