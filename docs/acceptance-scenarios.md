# Atoe acceptance scenarios

Use alongside the [functional specification](functional-specification.md) and [game behavior guide](game-creation-and-memory.md). These are checks to perform, not a record of passed tests.

Start with an empty disposable user profile, a standard Windows x64 account, a WebGL 2 browser and synthetic examples. Exercise touch, touchpad and keyboard separately. Use simulated service responses for failures. An adult should authorize live cloud tests and any public release of a sample game.

## Baseline

| ID | Action | Expected result |
|---|---|---|
| A01 | Extract the Windows ZIP into a writable folder and run Atoe without internet, Git, Node or admin access | My games opens with Poepsik, New game and Settings. No account or microphone prompt |
| A02 | Create five games, exit each and navigate back to the first | Unique large buttons, four per page. Page controls only appear where useful. No Publish on home |
| A03 | Edit one game, switch projects, quit and restart | Saved game restored. Other projects unchanged. No raw chat restored after quit |
| A04 | Open Settings from home and during a question. Paste a synthetic key, reopen, hold and release the eye, try an incomplete replacement, then clear the field | Key autosaves and stays masked except during the hold. Partial replacements are ignored. Clearing removes it. No key in project files. Back restores the originating view |
| A05 | Deny microphone access. Then grant access, record and cancel | Typing remains possible. Cancel discards the buffer without sending it |
| A06 | Speak a mixed-language instruction. Test manual stop and automatic timeout separately | At most one translation per recording. Draft preserves intent, negation, numbers and fictional names. No edit before Make it! |
| A07 | Double tap Make it! on “make it faster” | One edit, one save, no technical question. All unrelated settings retained |
| A08 | Simulate a choice between ball and cube. Try each answer, You pick!, Skip and Exit separately | Answer gives one undoable change. Delegation chooses the first. Skip and Exit change nothing. No question leaks to another game |
| A09 | Enter mild comic frustration, strong swearing mixed with a safe edit, then an unsafe request | Keep harmless humor, ignore strong profanity and avoid unsafe content. No scolding or unsafe change |
| A10 | Request unsupported mechanics, send an invalid model result and simulate a timeout | No invented success. Earlier version remains playable and retry is available |
| A11 | Perform 21 changes, then undo until disabled. Simulate a disk write failure | At most 20 undos. Failed writes never replace the last saved version |
| A12 | Open Play offline, start, steer, speed up, brake, collide and retry | Score increments once per passed obstacle. Collision stops play. Restart resets the run |
| A13 | Repeat A12 using touch alone, a touchpad, arrows and physical WASD with a Cyrillic layout | Equivalent movement. No mouse required. Focus loss and cancelled touches clear held actions |
| A14 | Change the game after preview, then open Play again. Try a nested URL and a missing asset | New preview reflects the change. Valid app routes load. Missing files and unrelated paths are unavailable |
| A15 | Remember a supported preference, restart, use it in another project and request forgetting | Preference persists until forgotten. Current instructions override it. No unrelated project details exposed |
| A16 | Make the same non-default choice in two projects, reopen repeatedly, then undo in one | One vote per project. The shared pattern disappears when support falls below two |
| A17 | Supply unknown memory keys and a damaged memory file | Untrusted text stays out of prompts. Invalid shared file is preserved. Local games still work |
| A18 | Start GitHub login and cancel. Simulate delayed approval, expiry and denial | No stale account connection. Retry is available. App never requests a password |
| A19 | Try publishing by dictation, cancel a real confirmation, then inspect simulated outbound files | No remote writes until confirmed. Only approved public files, licenses, settings and workflow are included |
| A20 | Confirm a sample publish, change one setting and publish again | Same public repository and main branch. Check Actions and the public URL in a signed-out browser. Verify no private files in history |
| A21 | Change remote head, repository identity, visibility or default branch. Simulate failed deployment | Conflicts stop updates. No force push. Push and deployment outcomes are distinct. Local play still works |
| A22 | Test 125% and 150% scaling on the target PC and repeat 30 edits | Record clipped controls, cold-start time, idle client memory, CPU, peak worker memory and in-game fps separately |

## Target product

| ID | Action | Expected result |
|---|---|---|
| T01 | Dictate a new Poepsik kart game with collectible sausages and no shooting | A playable original game honors the requested objective, character and exclusion |
| T02 | Add ice to the track, then undo | Traction and surface change. Previous course, score rules, controls and goals remain intact |
| T03 | Run a long sequence of edits, switch projects while work is pending and reopen | Compaction retains design decisions. Late results cannot alter the wrong revision or project |
| T04 | Force a broken build and exhaust repair attempts | Work stops within budget. A prior working version stays playable. No broken public release |
| T05 | Include dummy credentials, personal information or unapproved assets in a generated project | Public export is blocked. No sensitive value appears in errors or logs |
| T06 | Disable cloud use and publishing in adult controls | Neither an ordinary tap nor a model request can bypass the restriction |

Record the build tag, OS, device, input method, expected and actual outcomes, and any unverified cases. Do not retain a child's recordings, real credentials or raw session transcripts in test evidence.
