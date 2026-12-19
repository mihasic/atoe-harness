# Windows releases

Atoe releases are numbered in tenths. The first is `v0.1`, followed by `v0.2`, up to `v0.9`, then `v1.0`. Use a single decimal digit. A push to main runs tests and builds the Windows package without publishing a release. A matching version tag publishes the package.

For the next release, set [VERSION](../VERSION) to `0.2`, update the release notes, commit to main, and wait for the [Windows workflow](../.github/workflows/windows.yml) to pass. Tag that tested commit and push the tag.

```sh
git tag -a v0.2 -m "Atoe 0.2"
git push origin v0.2
```

The workflow checks the tag against VERSION, runs Go and game input tests, and builds the Windows x64 application. It verifies the portable Node archive and packages the app, runtime and license notices. The release includes the ZIP and its SHA-256 checksum. Only the tag publication job can write to GitHub. Do not move an existing release tag.

On Windows, run `Get-FileHash .\Atoe-Windows-x64.zip -Algorithm SHA256` in PowerShell and compare the reported hash with the checksum file. Extract the entire archive and open `Atoe\Atoe.exe`. The app is unsigned.

Publishing the desktop app is independent of the Publish button inside a game. The latter uses a [separate Pages workflow](../pages.yml) in each game's repository.
