# Developer Skills

A collection of opinionated open-source development skills for coding agents, covering Go, Python, and Go CLI development.

## Skills

| Skill | Covers |
|-------|--------|
| `go-cli-developer` | Standalone Go CLI development with Cobra and Viper — root and subcommand wiring, dual-stream logging and output, 4-tier credential resolution, E2E and unit testing, GoReleaser publishing, and changelog practices. |
| `go-developer` | Shared Go conventions — struct and interface design, error wrapping, concurrency, `os/exec` command execution, TTL caching, `slog` logging, context, REST clients, AWS SDK v2, 1-to-1 table-driven testing, and commenting standards. |
| `python-developer` | Shared Python conventions (3.14+) — modern idioms and PEPs, typing, exception design, packaging with `uv` and Hatchling, Ruff and pyright tooling, pytest, logging, async, `httpx`, scripting, and docstrings. |

CLI tooling standardizes on Go; Python covers libraries, SDK packages, services, and automation.

Each skill ships a reviewer agent under `agents/reviewer.md` that runs after any code change in that language.

## Installation

Skills are installed by symlinking or copying them to `~/.agents/skills/`. Once installed, AI coding agents automatically discover and load them.

Clone the repo and link all skills to your local agents directory:

```bash
git clone -b main https://github.com/<org>/developer-skills.git
cd developer-skills
mkdir -p ~/.agents/skills
ln -sfn "$(pwd)/skills/go-developer" ~/.agents/skills/
ln -sfn "$(pwd)/skills/python-developer" ~/.agents/skills/
ln -sfn "$(pwd)/skills/go-cli-developer" ~/.agents/skills/
```

### Updating Skills

With the symlink in place, pull the latest changes from the cloned repo:

```bash
git pull origin main
```
