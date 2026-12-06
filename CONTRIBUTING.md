# Contributing

Thanks for helping with HASS PC Service.

## Development setup

Requirements: Go 1.25+, Python 3.13, and (for macOS work) Xcode command line tools.

```bash
cd agent
go test ./...
go vet ./...
```

Home Assistant integration tests:

```bash
uv venv --python 3.13 .venv
uv pip install --python .venv/bin/python pytest-homeassistant-custom-component ruff
.venv/bin/ruff check custom_components tests
.venv/bin/pytest -q
```

macOS SSID helper:

```bash
./scripts/build-ssid-helper.sh --run
```

## Pull requests

- Keep changes focused.
- Add or update tests for behavior changes.
- Update both `README.md` and `README.ru.md` when user-facing behavior changes.
- Run Go tests, `go vet`, Ruff and pytest before opening a PR.
- Describe platform testing: macOS / Windows / Linux, architecture, Home Assistant version.

## Platform adapters

The agent uses build-tagged `internal/platform` files. New OS work should keep the
common state/event model stable and put OS-specific calls behind the existing
interfaces. Do not add arbitrary command execution reachable from Home Assistant.

## Security

Please read [SECURITY.md](SECURITY.md). Never include tokens, pairing codes,
personal hostnames, SSIDs or device IDs in issues, screenshots or logs.

## License

By contributing you agree that your contribution is licensed under the MIT
license in [LICENSE](LICENSE).
