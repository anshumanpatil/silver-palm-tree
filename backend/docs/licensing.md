# Go API Licensing Decision

The project owner has accepted use of `github.com/tejzpr/go-swisseph` under the AGPL-3.0-or-later option.

- The binding is pinned to v1.0.2 in `go.mod` and is licensed AGPL-3.0-or-later.
- Swiss Ephemeris C source files bundled in the binding retain notices describing AGPL or Professional License options.
- Swiss Ephemeris data files are sourced from [aloistr/swisseph](https://github.com/aloistr/swisseph/tree/e28c26536716e03c4530c93d08996e8d1fbb6a23/ephe), commit `e28c26536716e03c4530c93d08996e8d1fbb6a23`; retain the [upstream licensing notice](https://github.com/aloistr/swisseph/blob/e28c26536716e03c4530c93d08996e8d1fbb6a23/LICENSE) and review data-distribution obligations before deployment.
- The Go API module is licensed under AGPL-3.0-or-later; the full license text is included as `LICENSE`. Preserve all upstream copyright and license notices in source and distributed images.
- Because this is a network-accessible service, review and implement the AGPL source-offer requirements for the exact version and deployment model, including making the corresponding source available to users of the service.
- Keep the binding pinned; review upstream provenance, license files, source headers, and changes before upgrading.

The existing PHP calculation library is GPL-2.0-or-later. Its code is not being copied wholesale into this Go module, but any port or adaptation may be a derivative work and must preserve applicable notices and license compatibility. Confirm the combined obligations with qualified counsel before public deployment. This document records the project decision and is not legal advice.
