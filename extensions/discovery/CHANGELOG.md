# Changelog

## [1.11.0](https://github.com/xraph/forge/compare/extensions/discovery/v1.10.0...extensions/discovery/v1.11.0) (2026-12-09)


### Features

* **discovery:** load deployment config and advertise reachable addresses ([b62611c](https://github.com/xraph/forge/commit/b62611c584e2a46508069ba1b25b73deec1ffcc4))
* **discovery:** send each route's body size and timeout limits over FARP ([#135](https://github.com/xraph/forge/issues/135)) ([e78ef33](https://github.com/xraph/forge/commit/e78ef33a5a3b9233518b71a0e37073b9d300f262))
* **telemetry:** bridge go-utils log lines to OTLP ([03b675a](https://github.com/xraph/forge/commit/03b675a732ed631efd248324721447a7521ceca1))


### Bug Fixes

* bumped confy version ([23956ac](https://github.com/xraph/forge/commit/23956acc2994e5b71c156146ae03cc726bdf5df6))
* **consensus:** make raft safe and wire the service, verify farp schemas ([#130](https://github.com/xraph/forge/issues/130)) ([2a6c517](https://github.com/xraph/forge/commit/2a6c517cef406502503d274493ff9d10072dc20f))
* **deploy:** enforce runtime identity and export boundaries ([3ed25d8](https://github.com/xraph/forge/commit/3ed25d8e44d7e9ee6b3dd447bd126c7eb1df7938))
* **discovery:** keep internal and unencodable metadata out of the route table ([#137](https://github.com/xraph/forge/issues/137)) ([e962ce7](https://github.com/xraph/forge/commit/e962ce7ee77993f9b635ce479a1d870e724fb0d3))
