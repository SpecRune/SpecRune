# Setting up Jev decisions

`specrune decide` can optionally call TypeSafe Jev (or a compatible gateway)
for semantic hints: request routing, review risk, review finding, spec
conflict and acceptance verifiability. It is disabled by default, only suggests,
and never changes task state, specs or gates.

## Where the config lives

User-level config only — never project `.specrune/config.yaml` (a project
`decisions` block is ignored):

- Linux: `~/.config/specrune/config.yaml`
- Windows: `%AppData%\specrune\config.yaml`
- macOS: `~/Library/Application Support/specrune/config.yaml`

`specrune decide --help` prints the path for the current OS. A legacy
`~/.specrune/config.yaml` is read only when the new path is absent; write new
settings to the new path.

## Check before asking

Check whether the user config already enables Jev (`decisions.enabled: true`).
Do not print the whole file or `api_key` into the conversation or logs. If it
is already enabled, restate the configured `model` and `base_url` and stop — do
not ask again or overwrite. Otherwise ask whether to set up Jev; "no" leaves the
user config unchanged.

## Interactive setup

If yes, ask one question per message with a recommended default:

1. **Service** — official TypeSafe Jev (`https://api.typesafe.ai`) or a
   compatible gateway (ask for its `base_url`; path prefixes are allowed).
   Default: official.
2. **Model** — official default `jev-1.16.0`; a gateway may use
   `provider/jev-x.y.z` or `provider/jev-latest` (for example
   `typesafe/jev-latest`). Bare `jev-latest` / `jev-preview` are rejected.
3. **API key** — the official service needs `api_key` (`api_key_required: true`,
   the default). A gateway may disable auth (`api_key_required: false`). Ask for
   the key only when auth is required; have the user paste it directly into the
   config file or write it without echoing it. Never put it in the repo, shell
   history, commit, or reply.
4. **Optional tuning** — ask only if the user wants to change defaults:
   `timeout_ms` 3000 (100–30000) and `thresholds` for `request_route`,
   `review_risk`, `review_finding`, `spec_conflict`,
   `acceptance_verifiability` (each 0.0–1.0, default 0.80).

Preserve other top-level keys in the user config file. Write only the
`decisions:` block:

```yaml
decisions:
  enabled: true
  api_key: "<secret>"              # omit when api_key_required: false
  model: jev-1.16.0
  base_url: https://api.typesafe.ai
  api_key_required: true
  timeout_ms: 3000
  thresholds:
    request_route: 0.80
    review_risk: 0.80
    review_finding: 0.80
    spec_conflict: 0.80
    acceptance_verifiability: 0.80
```

Verify without sending a request: feed empty input to
`specrune decide request-route --text-file - --json`; `fallback/invalid_config`
means the YAML is wrong, while `fallback/invalid_input` (or
`missing_credentials` if no key is present) means the config parsed. Fix and
re-run setup if invalid; the first real `specrune decide` call verifies
connectivity.
