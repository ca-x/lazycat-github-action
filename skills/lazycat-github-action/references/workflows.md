# Workflow reference

## Keep scheduled workflows active

GitHub may disable public repository schedules after 60 days of inactivity. Scheduled runs, default-branch pushes and manual runs on that branch, tag pushes and Releases check `.github/lazycat-keep-alive.txt` on the caller's default branch even if application work fails or produces no changes. PRs, dry runs and cancelled runs skip this check.

The first run writes UTC time, run ID and attempt. Later runs refresh only when the recorded timestamp is missing, invalid, in the future or at least `keep-alive-interval-days` old (default 45, non-negative integer; 0 restores per-run commits). The default leaves 15 days before GitHub's inactivity cutoff.

Grant the reusable job `permissions.contents: write`. The activity commit uses the caller's `GITHUB_TOKEN` and stays in the caller repository during cross-repository publication. A rejected commit produces a warning. This commit does not trigger push workflows. Set this input under the reusable job to opt out:

```yaml
with:
  keep-alive: false
```

An already-disabled scheduled workflow needs to be enabled in GitHub Actions or with `gh workflow enable <workflow> --repo <owner/repo>`. GitHub reports automatic inactivity as `disabled_inactivity`; preserve workflows with `disabled_manually` when restoring inactive schedules. [GitHub schedule documentation](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule)

## GitHub Release cleanup

Configure cleanup in `.github/lazycat-action.yml`, not as a workflow input:

```yaml
release:
  cleanup:
    enabled: true
    keep_latest: 1000
```

Both values are defaults. `enabled: false` disables cleanup; `keep_latest` must be a positive integer. After successful Release/store work with a verified Release asset, the reusable workflow lists all Releases in the resolved `release-repository` (otherwise the current repository) before deleting older published Releases. It uses `GH_RELEASE_TOKEN` for a separate destination, otherwise the normal publication token. Order is publication time descending, not tag name or SemVer. Prereleases count; drafts do not. Preserve the current Release, GitHub's latest Release, and Git tags even when protected releases exceed the retention count. Deleting a Release removes its GitHub attachments but never invokes either store's deletion APIs.

Skip cleanup for PRs, dry runs, official-review pauses, and failed publication. Cleanup failure is visible without rolling back publication. Outputs expose `release-cleanup-enabled`, `release-keep-latest`, and `release-cleanup-deleted`. Direct composite callers only receive the first two configuration outputs and must own the post-publication cleanup lifecycle. Do not delete live historical releases merely while configuring this feature.

## Scheduled pull request

```yaml
name: Check LazyCat images
on:
  schedule:
    - cron: "17 3 * * *"
  workflow_dispatch:
permissions:
  contents: write
  pull-requests: write
jobs:
  lazycat:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      operation: auto
      config: .github/lazycat-action.yml
    secrets:
      LZC_API_HOST: ${{ secrets.LZC_API_HOST }}
      LZC_API_TOKEN: ${{ secrets.LZC_API_TOKEN }}
      APPSTORE_URL: ${{ secrets.APPSTORE_URL }}
      APPSTORE_TOKEN: ${{ secrets.APPSTORE_TOKEN }}
      APP_ID: ${{ secrets.APP_ID }}
      PRIVATE_STORE_GROUP_CODES: ${{ secrets.PRIVATE_STORE_GROUP_CODES }}
```

Keep `update.strategy: pull`. This uploads a validation Artifact and creates/updates a PR. It does not publish stores.

For mirror delivery, the reusable workflow first accepts optional `docker-mirror`, `ghcr-mirror`, and `registry-mirrors` inputs, then reads GitHub Variables named `LAZYCAT_DOCKER_MIRROR`, `LAZYCAT_GHCR_MIRROR`, and `LAZYCAT_REGISTRY_MIRRORS`. Missing inputs and Variables resolve to an empty string and fall back to a historical `image_template` or the built-in Docker Hub/GHCR defaults:

```yaml
with:
  docker-mirror: mirror.example/docker
  ghcr-mirror: mirror.example/ghcr
  registry-mirrors: quay.io=mirror.example/quay
```

These ordinary inputs and GitHub Variables contain only public Registry/path prefixes, never Registry credentials. Composite Action metadata cannot access `vars`; it exposes the same three lower-case inputs, so a composite caller maps `${{ vars.LAZYCAT_DOCKER_MIRROR }}` and its siblings through the caller's `with` block. Missing Variables become empty input values and safely fall back to same-named environment variables, historical templates, or built-in defaults.

For mutable mirror version sources with `bump: patch`, `migrate_on_mirror_change: false` under `images[].delivery` preserves the current reference when the digest is unchanged. Set `migrate_on_mirror_change: true` only when address-only migration is requested, together with `require_digest_match: true`. The next image check migrates a changed mirror registry/path after checking the new target platform and digest, using the already pinned current digest without accessing the old mirror. It retains the application version; dry-run reports the change without writing files. This is project configuration, not a reusable-workflow input. A `pull` workflow proposes the Manifest edit in its PR; `publish` commits it but does not replace an existing Release Asset or store version. A new application version is needed to distribute an updated LPK to installed applications. Ordinary versioned-tag updates remain unchanged.

For `operation: auto`, a manual `workflow_dispatch` checks an image version source but builds a Git version source, reading `package.yml.version` when no explicit version is supplied. Set the reusable workflow input `version: 1.2.3` to request an explicit build version. Tag pushes build. Schedules build Git version sources and check image version sources. An explicit `operation: check` with `version_source.type: git` resolves to `build` and validates the LPK without registry images; omit `image-id`. Explicit `check` still rejects Tag and Release events.

For automatic scheduled or manually dispatched direct publication with the official store enabled, `stores.official.continue_if_newer_version` defaults to true. A pending review equal to or newer than the selected version-source image candidate pauses the workflow; an older review lets that same candidate continue. The comparison happens before mirror verification, LazyCat delivery, and project-file edits; mutable `bump: patch` candidates are planned from the persisted source digest. The reusable workflow repeats the authenticated comparison against the final verified LPK immediately before official upload. Set the option to false to pause for every pending review. Plain Git sources pause for any pending review. For `type: git` with a pinned `embedded_image`, explicitly set `stores.official.continue_if_newer_version: true` to compare the discovered stable image version before editing files and the verified LPK again before official upload. Only a strictly newer version continues. Omitted or false keeps the conservative Git behavior. Missing mutable digest baselines and invalid/non-SemVer comparisons fail closed by pausing or returning an error; explicit operations, dry runs, `pull` strategy, and Tag/Release publication keep their existing behavior.

## Tag source build

```yaml
name: Publish tagged LPK
on:
  push:
    tags: ["v*"]
permissions:
  contents: write
  pull-requests: write
jobs:
  lazycat:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      operation: auto
      config: .github/lazycat-action.yml
      toolchains: go
      go-version: 1.25.x
      versioned-release-asset: true
    secrets:
      LZC_API_HOST: ${{ secrets.LZC_API_HOST }}
      LZC_API_TOKEN: ${{ secrets.LZC_API_TOKEN }}
      APPSTORE_URL: ${{ secrets.APPSTORE_URL }}
      APPSTORE_TOKEN: ${{ secrets.APPSTORE_TOKEN }}
      APP_ID: ${{ secrets.APP_ID }}
      PRIVATE_STORE_GROUP_CODES: ${{ secrets.PRIVATE_STORE_GROUP_CODES }}
```

Use `update.version_source.type: git`. The workflow updates `package.yml.version`, builds, uploads the Release Asset, and syncs the version to the default branch. An ordinary event tag uses canonical `v<version>`. With an explicit version, a matching SemVer event tag is preserved. A component tag such as `client-v0.1.38` must pass `version: 0.1.38` and end with the matching `-v<version>` suffix; the Action preserves the component tag as the Release identity and rejects a mismatched or unrelated suffix. Without an explicit version, noncanonical event tags fail closed. With `versioned-release-asset: true`, the Release filename is `<package-id>-v<version>.lpk`. The private store uses its verified Release Asset URL and SHA256; the official store uploads the same locally verified LPK bytes and SHA256 without receiving that URL.

## Private source with a separate Release repository

Run the reusable workflow in source repository A and set `with.release-repository: B/C`. Builds, source update commits/PRs, license and version synchronization stay in A. GitHub Releases, tags created for those Releases, LPK asset uploads, asset reuse, and store-reconciliation downloads use B/C. No source Git objects are pushed or copied to B/C; GitHub's generated source archives contain only B/C's own files.

Prepare these settings:

1. Create B/C and initialize it with a README or another commit. Make C public when users or a store must download the LPK without GitHub authentication. C needs no publishing workflow.
2. Create a fine-grained PAT with **Resource owner: B**, select **Only select repositories → C**, and grant **Repository permissions → Contents: Read and write**. The token owner must have write access to C. Complete organization approval or SSO authorization when the organization requires it. A GitHub App installation token with the same repository access and Contents write permission also works.
3. In **A → Settings → Secrets and variables → Actions**, create **`GH_RELEASE_TOKEN`** with that token. An organization Secret must authorize A. Store and map the Secret in the repository running the workflow, even when C belongs to another organization. A's built-in `GITHUB_TOKEN` cannot publish to another repository.
4. Set `update.strategy: publish` and, for source/tag builds, `update.version_source.type: git` in A's existing `.github/lazycat-action.yml`. Add the destination and explicit Secret mapping to A's caller workflow:

```yaml
name: Publish LPK
on:
  push:
    tags: ["v*"]
  workflow_dispatch:
permissions:
  contents: write
  pull-requests: write
jobs:
  lazycat:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      config: .github/lazycat-action.yml
      release-repository: B/C
      versioned-release-asset: true
      # release-target-commitish: main
    secrets:
      GH_RELEASE_TOKEN: ${{ secrets.GH_RELEASE_TOKEN }}
```

Keep the application's existing `toolchains`/version inputs and only map Secrets needed for enabled stores. Push an application tag such as `v1.2.3` in A, or run the workflow manually using `package.yml.version`.

| Parameter | Default | Meaning |
|---|---|---|
| `release-repository` | Current source repository | `owner/repo` receiving Releases and LPKs. Set in the reusable workflow's `with`, not in `release.github_repository`. |
| `release-target-commitish` | Source build/update commit for the same repository; destination default branch for another repository | Optional branch, tag, or SHA **in the destination**. Resolved to a destination commit before building. Used to create a missing Release tag; existing tags retain their target. |
| `GH_RELEASE_TOKEN` | `github.token` for same-repository publication | Required for cross-repository non-PR, non-dry runs. Used only for Release operations and final-note reuse, independently from `GH_REPO_TOKEN`. Excluded from buildscript and Docker environments. |
| `versioned-release-asset` | `false` | Set `true` to publish `<package-id>-v<version>.lpk` and support existing-asset store reconciliation. |

Leaving the destination empty preserves same-repository behavior. PR validation and dry runs do not require a destination token. An invalid repository/ref, missing cross-repository token, or inaccessible/uninitialized destination fails before the build. Store reconciliation verifies the exact asset and both GitHub/local SHA256 in B/C.

`release.github_repository` continues to select the **upstream release-note source**. Automatic note detection stays enabled by default. Published final notes from B/C are reused at the exact application tag when its expected LPK exists, using `GH_RELEASE_TOKEN`; ordinary upstream queries still use `GH_REPO_TOKEN` or A's `GITHUB_TOKEN`. To publish custom text instead of A's private Release body, use explicit `changelog`, or `release.use_github_release_notes: false` with `release.changelog_template`.

For the composite Action, pass `release-repository: B/C` and `env.GH_RELEASE_TOKEN` for final-note reuse. The caller still owns the actual uploader: configure its `repository: B/C`, `token`, and a target commit belonging to C. The composite step alone does not upload an LPK or create a GitHub Release.

## Historical LPK migration checkpoint

Before writing Release automation, run `git ls-files '*.lpk'`, then report the tracked file count and total bytes. Stop for an explicit yes/no confirmation immediately before deleting those files, even if broad repository editing was already authorized. A decline preserves every tracked LPK. Approval removes only the reported files, verifies the result, and adds `*.lpk` plus the generated output directory to `.gitignore`; ignore rules alone do not untrack files. Never rewrite history or backfill older Releases without a separate request.

## Go Template Manifest workflow safety

Detect standalone `if`/`else`/`end`/`with`/`range` controls before parsing; you must never evaluate a repository Go Template Manifest. Protect and restore exact control lines, leave inline expressions unchanged, and fail closed on collisions, invalid protected YAML, marker loss/duplication, ambiguous targets, or an unexpected template diff. Compare control lines before/after and run the actual LazyCat build or validation command.

## Release-triggered private/official publication

```yaml
name: Publish LPK
on:
  release:
    types: [published]
permissions:
  contents: write
  pull-requests: write
jobs:
  lazycat:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      operation: auto
      config: .github/lazycat-action.yml
      changelog: ${{ github.event.release.body }}
    secrets:
      LZC_API_HOST: ${{ secrets.LZC_API_HOST }}
      LZC_API_TOKEN: ${{ secrets.LZC_API_TOKEN }}
      APPSTORE_URL: ${{ secrets.APPSTORE_URL }}
      APPSTORE_TOKEN: ${{ secrets.APPSTORE_TOKEN }}
      APP_ID: ${{ secrets.APP_ID }}
      PRIVATE_STORE_GROUP_CODES: ${{ secrets.PRIVATE_STORE_GROUP_CODES }}
```

Use `update.strategy: publish`. Configure only the repository/organization secrets required by enabled stores:

```text
LZC_API_TOKEN
LZC_API_HOST (optional PAT API override)
APPSTORE_URL
APPSTORE_TOKEN
APP_ID (optional)
PRIVATE_STORE_GROUP_CODES (optional)
```

New and generated callers map `LZC_API_TOKEN` only for LazyCat image delivery or official publishing. Do not add `LAZYCAT_TOKEN` as a redundant fallback when a PAT is available or confirmed working. The workflow does not create, copy, or synchronize GitHub Secrets. `LZC_API_HOST` is an optional PAT API override. `APP_ID` is optional. `PRIVATE_STORE_GROUP_CODES` is an optional comma-separated GitHub Secret; never expose it as a normal workflow input.

### Legacy-only compatibility

Keep `LAZYCAT_TOKEN` only when an existing caller still has an lzc-cli session token and PAT migration is not yet available or authorized:

```yaml
secrets:
  LAZYCAT_TOKEN: ${{ secrets.LAZYCAT_TOKEN }}
```

This is a compatibility exception, not a default example. Do not map both `LZC_API_TOKEN` and `LAZYCAT_TOKEN` for speculative fallback. After the PAT path is confirmed, keep only `LZC_API_TOKEN`. The reusable workflow continues to accept the legacy Secret separately so old callers do not break.

Publishing callers must assign required Secrets explicitly. `secrets: inherit` alone is not sufficient documentation and can hide that an Organization Secret has not authorized a newly added repository.

Organization and repository Secrets use the same names in the reusable workflow. The organization Secret must authorize the repository. For duplicate names, GitHub uses the most specific scope: Environment overrides Repository, and Repository overrides Organization. Treat organization Secrets as shared defaults and repository Secrets as deliberate overrides.

Official retry is configured in `.github/lazycat-action.yml`, not as a workflow input:

```yaml
stores:
  official:
    retry:
      enabled: true
      max_attempts: 3
      initial_delay: 2s
      max_delay: 30s
      max_upload_timeout: 600s
```

LPK upload timeout starts at 30 seconds and doubles on each retry, capped by `stores.official.retry.max_upload_timeout` (default `600s`, minimum `30s`). The default three attempts allow 30, 60, and 120 seconds; additional attempts allow 240, 480, then 600 seconds. A custom cap such as `90s` gives 30, 60, 90, 90 seconds. This timeout is separate from the backoff wait (`initial_delay`/`max_delay`). Application checks and review submission retain their existing timeouts; caller cancellation/deadlines still stop the upload.

It defaults to enabled with three total attempts (the initial request plus up to two retries) and exponential backoff with full jitter. Set `enabled: false` to disable it; setting only `max_attempts` customizes the attempt limit. Upload/check failures retry status-less connection/TLS/reset failures, HTTP 429, and HTTP 5xx. Review creation retries only HTTP 429; ambiguous review network/5xx outcomes are returned without replay. HTTP 400 and other 4xx responses are not retried. Cancellation and deadline expiry stop requests and waits. A retry before review reopens the LPK and repeats the application existence check; credentials resolve once.

Store steps are independent. A private-store failure does not suppress the official attempt. When both stores are enabled, an official failure is reported as a warning and `failureReason: official-publish-failed` while the private result remains available; an official-only workflow still fails. With official disabled, no official lint blocking or publication path runs. Compatibility lint such as unknown `container_name` stays visible without blocking private publication.

Official errors retain HTTP status and `store.official.upload`/`store.official.review`. The Action never prints a raw response body. It may display a bounded single-line JSON `message`, `msg`, string `error`, or nested `error.message`/`error.msg` after credential-marker suppression.

## Existing Release/store reconciliation

A scheduled or manually dispatched workflow with `update.strategy: publish` is also a repair loop. When image inspection is unchanged but the current version lacks a Release or, with `versioned-release-asset: true`, the exact `<package-id>-v<version>.lpk`, the reusable workflow runs `operation: build` to create and verify the missing artifact before continuing through the normal Release path. When the exact asset already exists, it may download it and fill a missing official or private-store version without rebuilding. Existing assets require the GitHub `sha256:` digest plus a matching locally recomputed SHA256; stores publish or skip independently. Never guess a different filename, version, or digest.

With `update.version_source.bump: patch`, a mutable image digest change produces the next patch version before this Release flow runs. A repeated workflow against the same digest retains the current version; Release reconciliation and per-store `skip_if_version_exists` remain independent duplicate-publication safeguards.

## Source build mapping

| Source | Config toolchain | Workflow input | Required target |
|---|---|---|---|
| Go Exec | `go` | `toolchains: go` | `GOOS=linux GOARCH=$LAZYCAT_TARGET_ARCH` |
| Rust Exec | `rust` | `toolchains: rust` | target triple matching `LAZYCAT_TARGET_ARCH` |
| TypeScript static | `node` | `toolchains: node` | architecture-neutral files |
| TypeScript Exec | `node` | `toolchains: node` | packaged runtime matching `LAZYCAT_TARGET_ARCH` |
| Docker buildscript | `docker` | `toolchains: docker` | Buildx `$LAZYCAT_TARGET_PLATFORM` |

For a real Go source reference, inspect `lazycat-contrib/cat-led`. For a Rust + Node musl reference, inspect `lazycat-contrib/lazycat-neko-webshell`. The latter pins `protoc` from the official GitHub Release with SHA256 verification because Ubuntu's packaged compiler may not support Protobuf Edition 2023. Native dependencies required by Tag publication must be available from the shared buildscript path, not only from a pull-request setup step.

Runner architecture changes only the Action host binary. The build output must match `project.target_arch`, which defaults to amd64 and may be arm64. Use `enable-qemu: true` when Dockerfile execution crosses architectures.

## Direct composite operations

Use the composite Action directly only when another workflow owns GitHub Releases:

The caller also owns checkout and project toolchains. Use the Node.js 24-compatible official majors:

```yaml
- uses: actions/checkout@v7
- uses: actions/setup-node@v7
```

Replace legacy v4 checkout/setup-node steps when updating an existing caller-owned workflow.

```yaml
- uses: ca-x/lazycat-github-action@v1
  id: publish-private
  env:
    APPSTORE_URL: ${{ secrets.APPSTORE_URL }}
    APPSTORE_TOKEN: ${{ secrets.APPSTORE_TOKEN }}
    APP_ID: ${{ secrets.APP_ID }}
    PRIVATE_STORE_GROUP_CODES: ${{ secrets.PRIVATE_STORE_GROUP_CODES }}
  with:
    operation: publish-private
    config: .github/lazycat-action.yml
    version: 1.2.3
    lpk-path: dist/application.lpk
    download-url: https://github.com/acme/example/releases/download/v1.2.3/application.lpk
    sha256: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
    changelog: Release notes
```

The LPK path must remain under the project root. The Action reopens the LPK, checks package/version, and computes SHA256 before sending store metadata.

When `skip_if_version_exists` is enabled, `store-results` includes `skipped`, optional `onlineVersion`, and optional `skipReason`. Equal versions use `version-already-online`; valid SemVer online versions greater than the candidate use `online-version-newer` while `allow_downgrade: false`. Explicit rollback authorization continues publishing, and a non-SemVer value is compared only for exact equality. Decisions are independent per store and happen before write credentials are used. Status-less connection failures, HTTP 429, and HTTP 5xx receive up to three exponential-backoff attempts; not-found publishes; other errors or retry exhaustion stop. `dry-run` remains network-free.

## Independent license commits

Keep `update.sync_license: true` by default. The reusable workflow commits the `license-file` snapshot separately as `chore: sync upstream license to <license> [skip ci]` before staging package-version and Manifest updates. A license-only `check` still creates a PR under `pull` or pushes a commit under `publish`, without a version bump or rebuild of an existing Release. Tag/Release publication synchronizes the default branch in separate license and version commits. The composite Action updates files only; caller-owned workflows must use `license-changed`, `license`, and `license-file` to preserve this separation.

License API or parser failures are warnings and must not stop build/publish tasks. Prefer a valid GitHub API SPDX ID, then use `github.com/google/licensecheck` on the actual LICENSE text; uncertain/multiple text matches preserve the existing value. Do not synchronize during dry runs, existing-LPK store submissions, or the initial official-review pause.

## Publish source-built embedded images

Use `update.strategy: publish`, `update.version_source.type: git`, and `build.toolchains: [{kind: docker}]`; pass `toolchains: docker` to the reusable workflow. Docker and Buildx are required even when `run_buildscript: false`. Enable the buildscript if it prepares an upstream source checkout. `auto` with a Git version source builds on scheduled, manual, Tag, and Release events; version identity comes from Git/package metadata, not upstream registry tags.

Buildx and optional QEMU are set up by the reusable workflow. Cross-platform `RUN` instructions require emulation or a native builder; the output is checked against `project.target_arch`. The full embedded LPK follows the existing versioned Release/SHA256/store flow. Keep local aliases out of the Action's managed registry images; mixed checks skip embedded targets. See the repository's `examples/docker-embed` for a complete configuration with stores disabled. Enable only the user's selected store and preserve official-publication gates.

## GitHub repository Website credentials

Website synchronization defaults to `update.sync_homepage: true` and only fills an empty current repository Website after successful builds/checks. Optional `GH_REPO_TOKEN` should be a PAT with target-repository Administration: write permission; `contents: write` on a workflow token is generally insufficient for repository settings. Pass `GH_REPO_TOKEN: ${{ secrets.GH_REPO_TOKEN }}` under reusable-workflow `secrets`, or under the composite Action step's `env`. Missing permission/API errors warn and continue; do not increase unrelated permissions to suppress them. Non-GitHub/local execution, unsupported Enterprise hosts, dry runs, PR events, official-review pauses and existing-LPK store publication skip this metadata update. Keep existing Websites, and never update the upstream repository named by the package URL.

## Release-note inputs and output

Keep automatic same-version GitHub Release-note detection enabled by default with `release.use_github_release_notes: true` in `.github/lazycat-action.yml`. Set it to `false` for template-only notes. Configure `release.github_repository` when the package homepage does not identify the upstream. `release.changelog_template` supplies the persistent template; `with.changelog-template` overrides it for a run. An explicit `with.changelog` is literal, wins over both templates, and skips automatic lookup. Avoid setting a placeholder `Release ...` changelog in callers that should detect upstream notes.

Both entry points expose the resolved multiline `changelog` output. The reusable workflow keeps it as source Markdown for GitHub Release bodies and recovery builds. Both stores convert it at submission using `release.store_changelog_format: plain` (default); use `markdown` to preserve the source. See [configuration.md](configuration.md#release-and-store-changelogs) for all variables, defaults, exact-version tag matching, fallback behavior, and a disabled example.

Bodies from same-version Releases in the current publication repository are final only when the expected application LPK is already attached; API and event recovery both reuse them without another template pass. Explicit `changelog` and `changelog-template` inputs still override them. Manual Releases without the LPK provide raw template data. Disabling `release.use_github_release_notes` skips this reuse. Notes and templates have a 64 KiB UTF-8 limit; oversized automatic bodies fall back to the template, preserving safe forwarding through nested Action inputs.

## Target-owned publication of private build artifacts

Use this mode when the source repository must not receive cross-repository credentials. The source stays private and builds an `lpk-<version>` Actions Artifact only. A workflow in the public publication repository uses `schedule` (for example every half hour) and `workflow_dispatch` (immediate manual run). It pulls the source artifact; it does not checkout or build private source. There is no credential-free cross-repository push: `GITHUB_TOKEN` is limited to its own repository, and private artifact downloads require source authorization.

In the target repository, configure `SOURCE_REPO_TOKEN`: GitHub personal Settings → Developer settings → Personal access tokens → Fine-grained tokens → Generate new token; select the source Resource owner, Only select repositories → the private source repository, Repository permissions → **Actions: Read-only**. Metadata read is automatic; do not add Contents Read or write permissions. Complete source-organization approval and PAT policy requirements. Save it only in the target's Settings → Secrets and variables → Actions → Secrets. Never copy the agent's existing local `gh` token into a Secret.

Set target Variables for source `owner/repo` and trusted branch. Select only successful push/manual runs of the exact source workflow, reject pull requests/forks and expired artifacts, and download only the expected versioned LPK Artifact with `actions/download-artifact@v8` using its `repository`, `run-id`, `name` and `github-token` inputs. Verify the package ID, SemVer, architecture, local SHA256 and runtime-file allowlist before upload. Do not publish raw source Release notes or source build logs by default. Use the target's own `GITHUB_TOKEN` with `contents: write` for Release operations, and point new tags at target-owned commits. Download/read back remote assets and verify hashes; reject attempts to replace different bytes at an existing version.

Document the target's Actions entry, first dry run, token expiration and approval handling, and exact required Variables/Secrets in its README. Keep all enabled store steps in the same workflow after Release creation: events caused by `GITHUB_TOKEN` do not normally start another release-event workflow. Keep unrequested stores disabled; any enabled store uses its normal target/organization store credentials. Source remains build-only with no new cross-repository Secret.

### CNB delivery

For a reusable workflow caller with `delivery.mode: cnb`, merge these keys into the calling job. Omit `cnb-repo-slug` if the GitHub Variable `CNB_REPO_SLUG_LOWERCASE` is set.

```yaml
with:
  cnb-repo-slug: team/app
secrets:
  CNB_TOKEN: ${{ secrets.CNB_TOKEN }}
```

For a composite Action step use the following environment.

```yaml
env:
  CNB_REPO_SLUG_LOWERCASE: ${{ vars.CNB_REPO_SLUG_LOWERCASE }}
  CNB_TOKEN: ${{ secrets.CNB_TOKEN }}
```

Keep the default `docker.cnb.cool` unless the owner specifies a trusted `CNB_DOCKER_REGISTRY`. Keep source Registry credentials separate. Never put the token in the project YAML or expose it to untrusted PRs.
