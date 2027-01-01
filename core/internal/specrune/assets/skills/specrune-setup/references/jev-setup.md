# Setting up Jev decisions

`specrune decide` optionally calls TypeSafe Jev (or a compatible gateway) for
hints; disabled by default, hints only.

User-level only — never project `.specrune/config.yaml` (ignored).
`specrune decide --help` prints the path (Linux `~/.config/specrune/config.yaml`,
Windows `%AppData%\specrune\config.yaml`, macOS
`~/Library/Application Support/specrune/config.yaml`); legacy
`~/.specrune/config.yaml` is read only when absent.

Check `decisions.enabled` without printing file or `api_key`. If true, restate
`model`/`base_url` and stop; else ask; "no" writes nothing.

If yes, ask one question per message:
1. Service: official `https://api.typesafe.ai` (default) or gateway `base_url`.
2. Model: `jev-1.16.0` default; gateway may use `provider/jev-x.y.z` or
   `provider/jev-latest`; bare aliases rejected.
3. `api_key`: needed by default; gateway may set `api_key_required: false`. Ask
   only if required; user pastes it into the file or write without echoing;
   never in repo, history, commit or reply.
4. Optional: `timeout_ms` 3000 (100–30000); `thresholds` for the five decide
   entries (0.0–1.0, default 0.80).

Preserve other top-level keys; write only:

```yaml
decisions:
  enabled: true
  api_key: "<secret>"  # omit when api_key_required: false
  model: jev-1.16.0
  base_url: https://api.typesafe.ai
  api_key_required: true
  timeout_ms: 3000
```

Verify offline with empty input: `invalid_config` = bad YAML;
`invalid_input`/`missing_credentials` = parsed.
