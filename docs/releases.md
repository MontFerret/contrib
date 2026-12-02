# Contrib releases

## Release a module

Run module release targets from a clean `main` branch synchronized with
`origin/main`. Prefix a module release command with `RELEASE_CHECK_ONLY=1` to
verify the plan without creating a commit, tag, or remote change.

Validate the target first. For example:

```sh
make test-unit xml
make lint xml
```

Module releases use annotated tags of the form `modules/<module>/v<version>`.
For nested modules, include the full module path, for example
`modules/db/redis/v1.0.0-rc.5`.

| Goal | Command |
| --- | --- |
| Bump the patch, minor, or major version of one module | `make release-patch xml`, `make release-minor xml`, or `make release-major xml` |
| Set an exact version | `make release-pre xml 1.0.0-rc.1` |
| Bump the latest matching prerelease | `make release-pre xml rc` |
| Bump matching prereleases for all modules | `make release-pre-all rc` |

Bulk prereleases prompt once for a base version when modules have no initial
tag. Use `RELEASE_PRE_BASE_VERSION=1.0.0 make release-pre-all rc` to supply the
base version in a non-interactive run.

A single-module release updates and validates `ferret.yaml`, creates a release
commit when the version changes, and atomically pushes `main` and the module
tag. A bulk release updates all affected manifests and pushes one release
commit with all tags atomically. A batch with more than three tags creates a
release commit even when the manifests already have the requested versions, so
the push to `main` triggers publication.

## Publish to the Ferret Registry

The [publication workflow](../.github/workflows/publish-module.yml) handles
individual `modules/**/v*` tag pushes and discovers tags on commits introduced
by pushes to `main`. GitHub suppresses tag push events when more than three tags
are pushed together. Discovery on `main` covers those batches.

For each tag, the workflow uses Barn's Go API to validate the exact tagged
source and prepare the Registry records. It opens a ready-for-review PR for the
module version. The release appears in the Registry after that PR passes Barn
CI and is reviewed and merged. [Barn repository](https://github.com/MontFerret/barn)

Each tag runs independently, and duplicate triggers for the same tag are
serialized. Retrying updates an existing publication branch or succeeds
without changes when the version is already published.

### Retry or backfill

Dispatch the workflow from `main` with either the exact module tag or the full
release commit SHA. A commit selects every module release tag that points to it.
Use a commit with at least one module release tag. The workflow validates the
release with its current publisher tooling and uses the historical module
source.

```sh
gh workflow run publish-module.yml --repo MontFerret/contrib --ref main \
  -f release_ref=modules/db/redis/v1.0.0-rc.5
```

Check the workflow's per-module results and the resulting Barn PRs. Run
`make test-publisher` for publication discovery and preparation tests. The
discovery tests require Git, Bash, and `jq`.

## Release a support package

Support packages use annotated tags of the form `pkg/<package>/v<version>` and
are distributed as Go modules. Barn indexes module releases under `modules/`.
Validate the package before tagging:

```sh
make test-packages common
make lint-packages common
```

| Goal | Command |
| --- | --- |
| Bump the patch, minor, or major version | `make release-package-patch common`, `make release-package-minor common`, or `make release-package-major common` |
| Set an exact version | `make release-package-pre common 0.1.0-rc.1` |
| Bump the latest matching prerelease | `make release-package-pre common rc` |

After tagging, update the module requirements that use the released package:

```sh
make update-package common 0.1.0
```
