Browser testing with Playwright: when verifying a bug fix, major gameplay/UI change, or when asked to test the game, run a headless browser test using Playwright and the system browser rather than downloading a separate browser binary.

Always prefer the system browser:
- Set `PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1` (already set in the environment) and use `playwright-core` (e.g. `npm install -D playwright-core`) so no large browser download occurs.
- Launch Chromium using `executablePath: process.env.ATOE_BROWSER_PATH` when set, or fall back to `channel: 'chrome'` / `channel: 'msedge'`.
- Serve the built game (`dist/`, `build/`, or `.`) on `127.0.0.1` using an ephemeral port, run the test headlessly, and always close both the browser and temporary server in a `finally` block.
- Verify: zero `pageerror` or uncaught console errors, the game canvas/UI renders and starts cleanly, and keyboard (Arrow keys + WASD + Enter/Space) and on-screen/touch controls work without a mouse.
- Keep test scripts lightweight (e.g. `tests/smoke.mjs` or `npm test`) and never commit large screenshots or temporary artifacts.
