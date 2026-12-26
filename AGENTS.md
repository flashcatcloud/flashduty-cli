# Agent Instructions

## Flashduty SDK Boundary

- Do not implement Flashduty public API endpoint clients directly in this CLI repository.
- If a CLI command needs an endpoint that is missing from `github.com/flashcatcloud/go-flashduty`, add the typed adapter to `go-flashduty` first, with focused SDK tests.
- The CLI should consume SDK methods and keep only command parsing, output formatting, and CLI-specific orchestration.
- Existing raw HTTP adapters in the CLI are migration debt. Prefer removing them as SDK coverage catches up.

## Agent Skill Maintenance

- `skills/flashduty/` is the canonical public `flashduty` agent skill (`SKILL.md`, `reference/*.md`, `scripts/`).
- After adding or modifying CLI commands or flags, regenerate and validate the reference cards:
  ```bash
  go run ./internal/cmd/skilldoc gen
  go run ./internal/cmd/skilldoc check
  ```

## Public Release Channels

Pushing a version tag (`vX.Y.Z`) runs `.github/workflows/release.yml` and publishes across all configured public channels:

| Channel | Mechanism | Notes |
|---|---|---|
| GitHub Releases | GoReleaser + `gh release upload` | 6-platform binaries (`linux`/`darwin`/`windows` × `amd64`/`arm64`), `checksums.txt`, signed provenance attestations, and `flashduty-skill-vX.Y.Z.zip` |
| CDN Mirror (`static.flashduty.com/flashduty-cli/`) | S3 upload in `release.yml` | Versioned release assets, `releases/latest`, `install.sh`, `install.ps1`, and `flashduty-skill-latest.zip` |
| npm (`@flashcatcloud/flashduty-cli`) | `npm publish --provenance` (`NPM_TOKEN`) | Wrapper version is injected from the git tag at publish time |
| `npx skills` (`npx skills add flashcatcloud/flashduty-cli`) | Reads `skills/flashduty/` from `main` | Updates immediately on merge to `main` |
| ClawHub / SkillHub / WorkBuddy | `clawhub skill publish` (`CLAWHUB_TOKEN`) | Publishes `skills/flashduty` as slug `flashduty` when `CLAWHUB_TOKEN` is configured; upstream ClawHub is indexed by domestic mirrors such as Tencent SkillHub / WorkBuddy. Users can also import `flashduty-skill-vX.Y.Z.zip` directly |
