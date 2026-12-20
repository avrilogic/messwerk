# Updates and vulnerabilities

```mermaid
flowchart LR
    N[audit.yml<br/>every night] -- finds something --> I[Issue in this repo]
    R[Renovate] -- security at once,<br/>the rest on Mondays --> P[Pull request]
    I & P --> A[Agent with the skill<br/>deps-update]
    A -- checks, short report --> J[Jean merges]
    J --> D[deploy/install.sh]
```

| | Finds | Where |
|---|---|---|
| `node scripts/deps.mjs audit` | known vulnerabilities, indirect packages too, and the standard library | `audit.yml` every night and on every change of a lock file; by hand |
| `node scripts/deps.mjs outdated` | direct dependencies that are not the newest, also new major versions | by hand |
| Renovate | new versions, as pull requests | `renovate.json`; meant to run in a repo of its own, `jean/renovate`. Not set up yet (2026-12-12); until then `outdated` by hand |

The nightly run keeps one issue, "Known vulnerabilities in dependencies". It
opens it, updates it and closes it once everything is clean.

Renovate compares with the OSV database only for direct packages. That is why
the nightly check exists as well.

Nothing rolls out by itself: after a merge somebody builds and installs
([installation.md](installation.md)).

## When something is found

Tell Claude Code: "fix the vulnerabilities". The skill
`.claude/skills/deps-update` knows the way from the finding to a tested
change. What cannot be updated yet is written down in
[versions.md](versions.md).
