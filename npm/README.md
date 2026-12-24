# @flashcatcloud/flashduty-cli

npm distribution wrapper for the [Flashduty CLI](https://github.com/flashcatcloud/flashduty-cli).

## Install

```bash
npm install -g @flashcatcloud/flashduty-cli
```

On install, the package downloads the prebuilt native `flashduty` binary for your platform (`darwin`, `linux`, `win32` on `x64` and `arm64`) and verifies its SHA-256 checksum against the release `checksums.txt`.

## Usage

```bash
flashduty login
flashduty whoami
flashduty incident list
```

Full documentation: [Flashduty CLI Docs](https://docs.flashduty.com/en/developer/cli).

## Environment variables

- `FLASHDUTY_MIRROR_URL` (or `MIRROR_URL`): override the release download mirror prefix (must start with `https://`; defaults to `https://static.flashduty.com/flashduty-cli`, falling back to GitHub Releases).
- `FLASHDUTY_NPM_SKIP_DOWNLOAD=1`: skip binary download during `postinstall`.
