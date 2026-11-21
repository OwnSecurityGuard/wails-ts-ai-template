# Wails TS AI Template

A production-ready Wails v3 + React + TypeScript + shadcn/ui desktop application template.

## What's inside

- **Five pages** — Overview, Database, Chat, Workspaces, Settings
- **Workspaces** — first-class isolation unit for sessions, data, memory, skills and directories
- **SQLite** — xorm + pure-Go driver, schema migrations, no CGO
- **AI module** — Eino ADK: streaming tokens, tool calls, cancellation, bounded retry
- **Trace viewer** — persistent run/step records with an in-app drawer and a separate native window
- **Self-updater** — SemVer policy, GitHub Releases / manifest sources, forced-update gate
- **i18n & a11y** — English / Chinese, keyboard reachable, reduced-motion aware
- **Full local gate** — `task check` covers Go tests, frontend typecheck/lint/test/build

MIT licensed. See [the full documentation](https://github.com/OwnSecurityGuard/wails-ts-ai-template) for architecture details.

## Create a project

```bash
# Latest version
wails3 init -n myapp -t https://github.com/OwnSecurityGuard/wails-ts-ai-template

# Pinned to a tag
wails3 init -n myapp -t https://github.com/OwnSecurityGuard/wails-ts-ai-template@v0.0.1
```

Pass `-mod github.com/you/myapp` (or `-git github.com/you/myapp`) so the Go module path,
frontend bindings imports and the app data directory all line up with your repository.
Without it Wails defaults the module path to `changeme`.

## Get running

```bash
cd myapp
npm --prefix frontend install
wails3 generate bindings -ts -i -d frontend/bindings
task check          # optional: run the full gate
wails3 dev          # development with hot reload
wails3 build        # production binary in bin/
```

## Configure AI

The app stores credentials in memory only — never on disk. After first launch, open
**Settings** and fill in your OpenAI-compatible base URL, API key and model. For local
testing you can also run `node scripts/mock-openai-server.mjs`.

## Customise

The module name you passed to `-mod` is wired into every Go import, the frontend
bindings import paths, `AppID` (which decides the data directory under your user data
home), `Taskfile.yml`'s `APP_NAME`, the package name and the build assets. Renaming the
project after creation needs the same sweep — see the original repo's README for the
full checklist.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for the development workflow and the local gate.

Licensed under MIT.
