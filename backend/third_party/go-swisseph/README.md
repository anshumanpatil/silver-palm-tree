# Local go-swisseph build patch

This directory contains the v1.0.2 source of [`github.com/tejzpr/go-swisseph`](https://github.com/tejzpr/go-swisseph), pinned in the parent module's `go.mod`, with upstream license files and source notices preserved.

The only local change removes an unused old-style `getenv` declaration from `swisseph/sweephe4.c`. With GCC 15 and current system headers, that declaration conflicts with the standard `getenv(const char *)` declaration and prevents normal CGO builds. The actual calls use the standard library declaration.

Review upstream tags and license notices before refreshing this local copy. Do not remove the upstream `LICENSE`, `LICENSE.dual`, or Swiss Ephemeris source headers.
