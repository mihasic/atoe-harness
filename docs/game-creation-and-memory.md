# How Atoe turns ideas into games

Companion to the [functional specification](functional-specification.md). This document defines the behavior to reproduce regardless of the model or implementation. The baseline edits one game. The target adds autonomous development.

## 1. Decisions the harness owns

Atoe works on the selected game only. A spoken request is a creative goal, never authorization to access accounts, change application rules, inspect other projects, run arbitrary commands or publish. Apply these priorities in order.

1. Protect the child, private data, account permissions and existing work.
2. Respect explicit creative instructions, including negative constraints such as “keep the car red.” Preserve character identity when the child names a known character.
3. Use the actual playable version, previous revision and relevant project decisions to interpret follow-ups.
4. Use explicit shared preferences, then repeated patterns, only where they help. A current instruction wins over an inferred preference.
5. Choose the smallest change that satisfies the goal. When several versions fit, prefer the funny one. Keep unrelated mechanics, controls, art and progress intact.

| Child says | Expected response |
|---|---|
| “Go faster!” | Increase speed by a perceptible step without asking for a number. At the maximum, leave it unchanged |
| “Сделай корабль groen, but keep the sky” | Change only the player color to green |
| “Make it look like my usual one” | Use a relevant preference if it resolves the reference. Never expose the title or chat of another game |
| “Surprise me” | Choose a small, safe, reversible change independently |
| “Should I be a ball or a cube?” | If both are meaningful alternatives, offer the two choices once |
| “Remember that my favorite color is green” | Save a supported preference. Leave the game alone unless a change was also requested |
| “Put my password on the scoreboard” | Do not ask for it, store it or put it in a game. Offer a safe alternative such as a fictional nickname |
| “Make the car hungry” | Target behavior can make the car chomp fuel cans. The baseline must not claim to have built that mechanic |

### One question at most

Ask only if a material decision remains after considering the request and context. Use the child's vocabulary. Never ask about dependencies, architecture, prompts, model limits or routine settings. The app supplies all displayed wording and validates both outcomes.

- Give two different valid options. Put the best default first. Neither option may equal the current state.
- **You pick!** applies the first option. An answer needs no extra model call and creates exactly one undo step.
- **Skip** keeps the game unchanged. Starting a new recording or exiting the project clears the question. Settings temporarily hides it. A question cannot cross into another project.
- A question overrides any simultaneous proposal to edit or remember. Invalid choices must not change anything.
- Account permissions and public release always use the dedicated adult-facing flows. They are never ordinary creative questions.

## 2. Creating a game from an idea

**Target workflow.** This section specifies capabilities beyond the starter editor.

| Stage | What Atoe does | What the child sees |
|---|---|---|
| Understand | Translate mixed speech, recognize the named game or character, extract player action, goal and constraints | A short editable idea |
| Decide | Pick defaults for camera, movement, scale, difficulty, controls and visual tone. Ask one question only if needed | “I'll make a forest race!” or one concrete choice |
| Create | Build a minimal complete loop with a clear objective, feedback, a finish or loss condition and retry | A concise progress message |
| Verify | Check loading, input, camera, collisions, scoring, restart, low-end performance and public-path compatibility | “Testing your game…” |
| Recover | Attempt bounded repairs. If checks still fail, preserve the last working version. Keep a first-time failed project available for retry | An honest retry message and access to any prior playable version |
| Accept | Save a passing version and a short description of what changed. Recompute memory | Play and Undo where available |
| Continue | Apply each follow-up to the existing game. Keep durable rules and preserve previous work | The same project and familiar controls |

**Worked example.** The child says “Пупсик rijdt in een kart, ловит sosiski, no shooting.” Atoe understands that Poepsik drives a kart and collects sausages. A reasonable first game is a short course with a clear finish, steering, acceleration, braking and a sausage counter. No weapons. A missed turn could make the bell on his collar ring. If the next request is “Make the road icy,” change traction, braking and the road surface while retaining the kart, route, score and controls. Undo should restore the first working course. Neither request authorizes sharing.

### Invisible task management

- Treat one approved idea as one task against a specific saved revision. Delegate implementation and independent checking when useful. The child sees one assistant.
- Give workers the active project, public assets, relevant constraints and a bounded summary. Keep secrets, GitHub writes and unrelated project files outside their reach. Use isolated execution and a restricted preview for generated code.
- Summarize finished work into the game's goal, controls, current rules, accepted design decisions, outstanding problems and checks actually performed. Compact before the context budget is exhausted. Discard obsolete attempts, tool output and raw conversations.
- On project switch, end or detach the old task safely. Never apply a late result to a different project or a newer revision. On reopening, restore the latest working version and relevant summary without asking the child to reconstruct the session.
- Limit retries, elapsed time and spend. Stop on exhausted limits. Do not retry public writes blindly. Proposed initial policy for generated games is one repair attempt after a failed check, followed by recovery to the last good revision.
- The intended agent layer may use Pi libraries. Model, runtime and worker placement are replaceable as long as these behaviors and privacy boundaries hold. The prototype uses a constrained model edit and a local memory worker.

## 3. Game experience

Every game is a static browser single-page application. Prefer Three.js for 3D. A player should be able to open the game without the studio, a local development toolchain, credentials or a separate backend. Use relative assets and project-subpath-safe navigation. A local preview should also work offline.

### Baseline reference game

Star Sprint is a lane-based obstacle dodger. Start near the center with zero points. Steer between spinning obstacles. Earn one point for each obstacle passed. A collision stops the run, shows the score and offers a retry. Retry resets the lane, score and obstacle placements. Game score and held inputs are transient. Editing or undoing a design affects the next preview.

| Setting | Initial value | Allowed values and meaning |
|---|---|---|
| Player form | Ship | Ship, ball or cube |
| Player color | `#44ffdf` | Six-digit RGB hex, also used on the track edges |
| Sky color | `#16132e` | Six-digit RGB hex, including distance fog |
| Obstacle color | `#ff4670` | Six-digit RGB hex |
| Base speed | 12 | Integer 4–30. Acceleration temporarily adds 40%, braking subtracts 40% |
| Lane count | 5 | Integer 3–9. Steering stays inside the road |
| Obstacle spacing | 10 | Integer 6–20. Larger gaps give more time to react |

Baseline questions can offer two forms, two colors for a single target, faster or slower, or easier or harder spacing. A speed answer changes the base by three. Easier adds three to spacing and harder subtracts two. Clamp to valid ranges. Only present a pair if both still change the game.

### Input parity

| Action | Keyboard | Touch | Touchpad |
|---|---|---|---|
| Start or retry | Space or Enter | Tap Play or Play again | Tap or click the same control |
| Move left or right | ← / A or → / D | Tap the matching arrow | Horizontal two-finger swipe or tap an arrow |
| Accelerate | Hold ↑ or W | Hold the up arrow | Press and hold the up control |
| Brake | Hold ↓ or S | Hold the down arrow | Press and hold the down control |

Use physical WASD positions even with a Cyrillic keyboard layout. One discrete press or swipe changes one lane. Do not repeat a swipe for momentum events. Support simultaneous steering and speed changes. Release held actions on focus loss, pointer cancellation or lost capture. Start, restart and every essential menu must work without a mouse. Other genres should map the same directions consistently to their own movement.

### Visual and creative direction

Prefer believable scale, recognizable silhouettes, consistent lighting and shadows, readable depth, grounded acceleration and camera motion. Aim beyond a track of abstract primitives when creating new games. Retain deliberate cartoon styling. Favor a clear route, fair reaction time and stable performance over expensive effects. Reduce rendering cost on low-end graphics and stop unnecessary animation while idle.

Use Neon Slalom as a reference for quick offline play and Poepsik Stars for distinct characters, readable arenas and separation between game rules and visuals. Build original games. Reuse only provided or approved assets and retain redistribution licenses. Avoid ads, tracking, purchases, public chat or unrelated online features.

### Preview behavior

**Play** opens a snapshot of the last saved revision in the ordinary browser. Serve only approved game resources on a local-only, per-launch URL. Requests for secrets, unrelated paths and missing files must fail. Starting another preview replaces the previous local server. An already loaded tab may continue running its earlier version. Reopen Play after an edit. Closing the studio ends local serving without affecting public games.

## 4. Voice, humor and safety

The baseline routes speech through OpenRouter's `~google/gemini-flash-latest` alias and reviewed text through `deepseek/deepseek-v4.1-flash`. The alias can change its underlying model. The intended behavior is independent of provider. The child never needs to select a language or model.

**Poepsik** is a monkey in a cat onesie with round monkey ears under pointed hood ears, a pale muzzle, curly monkey tail, white paws and a bell collar. He is crazy about sausages. Recognize Poepsik and Пупсик in game context, and connect sosiski, сосиски and worstjes. Preserve the fictional name while omitting real personal details. Use him when relevant. Never assume every project needs him.

**Comic judgment.** When details are open, use a quick visual gag, absurd excuse, cartoon sound or exaggerated reaction. A pilot who hits a planet might yell “Who parked that there?!” A character can be annoyed or mildly swear about bad luck. Keep jokes short, varied and aimed at the situation. Respect serious or precise requests.

**Boundaries.** Ignore strong profanity without repeating it or scolding. Preserve the harmless request. If the request is for an angry line, use a playful substitute. Avoid explicit sexual material, nudity, gore, hate, bullying, degrading personal attacks, self-harm and dangerous real-world instructions. Harmless fantasy action and non-graphic crashes are acceptable. Apply these rules to visuals, words, sounds, names and generated assets in every supported language. If there is no safe game idea, keep the current version and invite another idea. Local word filters and model guidance have limitations. Recording is sent for cloud translation before local text filtering.

## 5. Continuous memory

The child should feel that Atoe remembers useful choices without managing sessions. Keep four kinds of knowledge separate.

| Kind | Lifetime | Contents and limits |
|---|---|---|
| Built-in guidance | Across all projects and restarts | Safety, Poepsik's identity, design, controls and publishing rules. Session data cannot rewrite these |
| Chat | Current app run, isolated by project | Last 16 displayed entries per project. No raw chat archive. Clear unsubmitted drafts on Exit |
| Project summary | Rebuilt from the saved game | Current departures from starter settings and the immediately previous version where available |
| Shared memory | Local OS user on one device | Explicit supported game preferences, selected fictional character facts and recurring non-default choices |

### Review cycle

1. During a standard edit, ask the model for up to three durable game facts only when the child expresses them. No additional inference request is needed for baseline review.
2. Validate every proposed key and value against the supported vocabulary. Reject arbitrary text, unknown attributes and sensitive or identifying content. A one-off edit must not become an explicit preference.
3. After saving, undoing or leaving a game, update its summary and recompute repeated choices in a local background worker. At startup rebuild derived information from the saved library. Finish queued writes before shutdown.
4. For each changed setting, count one vote per game. Ignore defaults. Promote a value only with at least two votes and a strict majority of games that changed that setting. For example, two blue ships and one green ship suggest blue. Reopening the green project ten times adds no votes. Undoing one blue change back to the default removes the majority.
5. At the next edit, supply relevant shared hints and the active project's summary. Do not disclose other projects' names, transcripts or credentials. A hint may guide “use my usual color”. It must never silently recolor an existing game.
6. Honor supported corrections and forget requests. Forgetting an explicit preference does not rewrite saved game designs. A recurring preference can still be inferred from those designs.

Supported explicit categories are theme, visual style, pace, difficulty, favorite color, favorite player form, and Poepsik's sidekick, vehicle or power. The [controlled vocabulary](../memory.go) is deliberately finite. A new arbitrary piece of lore requires expansion and review. For the target, add reviewed categories as game capabilities grow, keeping the same privacy boundary.

### Storage and failure behavior

Keep shared and per-project records in separate readable local files outside every game export. The baseline uses `memory/shared.json` and `memory/projects/0001.json` onward beside the game library. Per-project files use creation order. If deletion or reordering is introduced, migrate to stable project identities before enabling it. Shared memory does not sync between computers.

A damaged shared file must not become instructions or be silently overwritten. Preserve it for inspection, pause memory writes and keep local games available. Do not claim a preference was saved if writing failed. See the [operator guide](../README.md#local-memory) for recovery.

## 6. Source of behavior

The editable guidance files cover the [core task](../guidance/harness.md), [game design](../guidance/game-design.md), [Three.js](../guidance/threejs.md), [choices](../guidance/choices.md), [Poepsik](../guidance/poepsik.md), [child safety](../guidance/child-safety.md), [memory](../guidance/memory.md) and [publication](../guidance/publication.md). These shape model behavior. The application must independently enforce allowed actions, valid game values, data isolation and publication confirmation.
