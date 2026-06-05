---
type: source
title: "Pi's env var interpolation in config"
slug: pi-env-interpolation-pattern
status: insight
created: 2026-06-04
updated: 2026-06-04
category: architecture
---
# Pi's env var interpolation in config
Pi supports three forms of value resolution in config values (auth.json apiKey, models.json apiKey/headers, custom provider config): `$ENV_VAR` and `${ENV_VAR}` for environment interpolation, `!command` for shell command output capture, `$$` / `$!` for literal escapes. The resolution chain is: CLI --api-key > auth.json > environment variable > models.json key. XOR's [[xor-configuration]] spec only shows `${...}` in a comment and lacks a formal resolution spec. This is a must-have for [[xor]] Phase 7.

Reference: Pi `providers.md`, `models.md`, `custom-provider.md`
*Category: architecture*
---
*Captured: 2026-06-04*
## Related
_Add links to related pages._