# Contrib development

Use the Go version in [go.work](../go.work) and the repository
[Makefile](../Makefile). Run `make modules` to see the paths the Makefile
accepts. For nested modules, use names like `db/sqlite`.

## Build, test, and lint

Run unit tests, lint, and format from the repository root:

```sh
make test-unit db/sqlite
make lint db/sqlite
make fmt db/sqlite
```

Omit the module name to run a command across all modules. For support packages
under `pkg/`, use `make packages` to list them and `make test-packages`,
`make lint-packages`, or `make fmt-packages` to check them.

## Validate module manifests

Each module has a `ferret.yaml` file that follows the
[Ferret Module Manifest v1 schema](https://schemas.ferretlang.org/module/v1.json).
Its `compatibility.ferret` field declares the module's supported Ferret range.

```sh
make install-manifest-validator
make validate-manifests
```

Release targets update the manifest version as part of the
[release transaction](releases.md#release-a-module).

## Run FQL integration suites

Put the CI-pinned Ferret Lab version on your `PATH`, build the Wire test
runtime, then run a suite:

```sh
go install github.com/MontFerret/lab/v2@v2.0.0-alpha.39
make build-cli
make test-integration db/sqlite
```

The test runner starts a Wire host for each selected suite, checks the
handshake with Lab, and stops the host after the suite. Omit the module name to
run all suites. The `web/html` suite needs Chromium with remote debugging at
`http://127.0.0.1:9222`. The
[integration workflow](../.github/workflows/integration.yml) documents the
service-backed Postgres and Redis test setups.

To start the test runtime directly:

```sh
./bin/runtime --listen=127.0.0.1:0
```

It prints a `wire+tcp://127.0.0.1:<port>` endpoint to stdout when the listener
is ready. Connect a Wire client to run queries with parameters.
`--browser-address` selects the Chromium CDP endpoint. `--log-level` adjusts
engine logging on stderr. SIGINT and SIGTERM shut down the host. Run
`make test-runtime` to test the harness.

## Update dependencies

- `make update-package <package> <version> [module ...]` updates support package
  requirements and sums. Omit module names to update every module that already
  requires the package.
- `make update-ferret <version>` updates the core Ferret dependency in the
  modules, support packages, and test runtime that require it.
