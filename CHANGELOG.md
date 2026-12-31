# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Added `gollmfaultserver`: a deterministic fake OpenAI-compatible server with scenarios for delays, cuts, invalid JSON, 429, 500, empty answers and context limits, a request recorder, an injectable clock and the `llm-fault-server` command.
- Initial project structure from the factory utility template.
