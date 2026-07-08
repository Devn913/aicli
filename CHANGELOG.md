# Changelog

All notable changes to aicli are documented here.

Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)  
Versioning: [Semantic Versioning](https://semver.org/spec/v2.0.0.html)

---

## [0.1.0] — 2026-07-08

### Initial MVP release

#### Added
- **Multi-provider LLM support**: OpenAI (GPT-4o, o3), Anthropic (Claude Sonnet/Opus/Haiku), Ollama (local models), Google Gemini, OpenRouter
- **Interactive TUI**: Bubble Tea-powered chat interface with streaming responses
- **File editing engine**: whole-file and search-replace strategies with atomic writes
- **Checkpoint system**: create/restore/list snapshots for safe undo of AI edits
- **Built-in agent tools**: `read_file`, `write_file`, `list_directory`, `search_files`, `run_command`, `web_fetch`
- **Git integration**: status, diff, add, commit support
- **Agent engine**: autonomous plan→execute→reflect loop with human-in-the-loop approval
- **Layered config**: TOML config with env var overrides, per-project `.aicli/config.toml`
- **CLI commands**: `aicli`, `aicli chat`, `aicli ask`, `aicli agent`, `aicli init`, `aicli version`, `aicli providers`
- **Slash commands**: `/add`, `/drop`, `/clear`, `/undo`, `/diff`, `/commit`, `/tokens`, `/agent`, `/help`
- Single Go binary — no runtime dependencies

[0.1.0]: https://github.com/Devn913/aicli/releases/tag/v0.1.0
