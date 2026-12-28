# LazyCat GitHub Action

[简体中文](README.zh-CN.md)

`ca-x/lazycat-github-action` checks Docker image versions, updates explicit LazyCat Manifest targets, builds LPK files, creates update pull requests, and attaches validated LPK files to GitHub Releases.

The Action uses [`github.com/lib-x/lzc-toolkit-go`](https://github.com/lib-x/lzc-toolkit-go) `v0.6.0`. Its compatibility baseline is `@lazycatcloud/lzc-cli` `2.0.9`.

## Start with your project

| Goal | Start here |
| --- | --- |
| Package a static site or Exec app | [Static](examples/typescript-static) · [Go](examples/go-exec) · [Rust](examples/rust-exec) · [TypeScript Exec](examples/typescript-exec) |
| Track a Docker image | [Stable tags](examples/docker-stable-lazycat) · [Mirror](examples/docker-mirror) · [Embedded images](examples/docker-embed) |
| Automate delivery | [Pull requests and Releases](#pull-request-and-release-workflows) · [Stores](examples/stores) |

### Preview locally before running CI

Download and extract the Linux archive for your architecture from [v1.5.5](https://github.com/ca-x/lazycat-github-action/releases/tag/v1.5.5) and set `cli` to the absolute path of the executable. Alternatively, build from source with Go 1.25+:

```bash
# In this repository
cli="$(mktemp -d)/lazycat-action"
go build -o "$cli" ./cmd/lazycat-action

# Change to your application's root. Or try the bundled fixture:
cd testdata/static-app
"$cli" doctor
"$cli" plan
```

`doctor` checks the configuration, project files, version and presence of declared tools offline. `plan` previews a manual `auto` run. It can query registries or GitHub, but does not edit the project, copy images, run builds or submit to stores. Add `--lang zh-CN` to a command or set `LAZYCAT_LANGUAGE=zh-CN` for Chinese summaries and hints. Use `"$cli" explain BUILD_FAILED` to look up a recovery step.

**No Action configuration yet?** For static/Exec projects without images, use `"$cli" doctor --config :source` and `"$cli" plan --config :source`. This selects Git versions, `pull`, `linux/amd64` and `dist/application.lpk`, with license/homepage sync and Release cleanup disabled. `"$cli" init` saves these defaults to `.github/lazycat-action.yml` without overwriting an existing file. Missing files never silently activate defaults. For services, Docker images, different paths or publication policies, use an explicit config from the examples above.

**Ready to package?** `"$cli" build` builds and verifies the current checkout, **not** the changes shown by an image plan. It can run project scripts; use only trusted repositories. It does not create a GitHub Release or submit to stores. Use `--config PATH` for a different config or `--config :source` without `init`.

### Preview on GitHub

As of `v1.5.0`, `@v1` supports `:source`, `language` and deferred builds. For a configured project, a manual preview needs no store secrets:

```yaml
on: workflow_dispatch
jobs:
  preview:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      dry-run: true
      keep-alive: false
      # config: ':source'   # Only for image-free static/Exec projects
      # language: zh-CN
```

Read the step summary for the outcome, version, target and next action. `dry-run` is the no-write switch: `pull` alone does not prevent Releases on tags or default-branch pushes. With dry-run **off**, the workflow may update files and deliver images before installing build tools. It installs requested Go, Node, Rust or Docker tooling only for a planned build or a missing Release artifact. The build verifies the saved selection and packaging metadata before resuming. A direct composite step still expects its caller to prepare the tools.

## Choose the interface

Both public entry points are supported and follow the floating `v1` release tag:

| Entry point | Reference | Use it when |
|---|---|---|
| Composite Action | `ca-x/lazycat-github-action@v1` | Your job already owns checkout, permissions, toolchain setup, and GitHub mutations. |
| Reusable Workflow | `ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1` | You want the complete LazyCat CI/CD path, including toolchains, pull requests, Artifacts, tags, Releases, assets, and store publication. |

Why is the reusable-workflow reference longer than an Action reference such as `KSXGitHub/github-actions-deploy-aur@v4.2.0`? GitHub uses different syntax for the two entry-point types. A repository-root `action.yml` is a step-level Action and uses the short `<owner>/<repo>@<ref>` form. A reusable workflow is a job-level workflow file, so GitHub requires `<owner>/<repo>/.github/workflows/<file>@<ref>`. The longer path does not mean a different repository or installation method; it selects the complete workflow instead of the single composite step.

Current official checkout and Node setup Actions use the Node.js 24 runtime. Self-hosted GitHub Actions Runners must be `v2.327.1` or newer. Caller-owned composite jobs should use `actions/checkout@v7` and `actions/setup-node@v7`; the reusable workflow also uses the current supported major lines for setup-go, github-script, Docker setup/login, pull-request creation, and build provenance.

Use the reusable workflow for normal CI/CD:

```yaml
jobs:
  lazycat:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      config: .github/lazycat-action.yml
    secrets: inherit
```

Use the composite Action directly inside an existing job:

```yaml
- uses: ca-x/lazycat-github-action@v1
  id: lazycat
  with:
    operation: build
    version: ${{ github.ref_name }}
```

Gitea Actions and Forgejo Actions users should call the composite Action directly with a fully qualified URL. The GitHub reusable workflow is not portable as-is. See [Using this Action with Gitea Actions and Forgejo Actions](docs/gitea-forgejo-actions.md).

Callers do not compile this repository. The bootstrap downloads a checksum-verified Action binary for the Runner architecture.

## Keep scheduled workflows active

The reusable workflow defaults to `keep-alive: true`. The first eligible run creates `.github/lazycat-keep-alive.txt` on the caller's default branch with the UTC time, run ID and attempt. Later runs skip the commit until the recorded time is at least 45 days old. Missing, invalid or future timestamps are refreshed immediately.

Set `keep-alive-interval-days` under the calling job's `with:` (non-negative integer, default 45; 0 commits on every eligible run). The default leaves a 15-day margin because [GitHub may disable public repository schedules after 60 inactive days](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule), before the next run can refresh the file.

The activity step runs at the end of scheduled runs, default-branch pushes and manual runs, tag pushes, and Release runs. PRs, dry runs, and cancelled runs skip it. The caller's `GITHUB_TOKEN` needs `contents: write` and must be allowed to commit to the default branch. Permission or branch-rule failures produce a warning. The token's commit does not trigger push workflows.

Set `keep-alive: false` in the reusable job's `with:` block to opt out. If a schedule is already disabled, re-enable it in GitHub Actions or with `gh workflow enable`. Standalone composite jobs manage their own GitHub commits.

## Keep source private and publish LPKs to another repository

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

## Fill an empty GitHub repository Website

`update.sync_homepage` defaults to `true`. After a successful `check` or `build`, the Action reads the current repository's Website (`homepage` in the GitHub repository API). If empty, it sets it to the valid HTTP(S) URL in `package.yml.homepage`. An existing Website is preserved; the upstream repository referenced by the package URL is never edited. This changes GitHub About metadata, so it does not edit package files, create a commit, or set the managed-file `changed` output.

This applies only to GitHub.com Actions with `GITHUB_SERVER_URL=https://github.com` and a valid `GITHUB_REPOSITORY`. Local runs, other hosts (including currently unsupported GitHub Enterprise hosts), empty/invalid package URLs, dry runs, pull-request events, failed builds/checks, official-review pauses, and existing-LPK store publish operations skip the update. API failures and insufficient permissions warn and do not fail subsequent work. The API calls have a combined 10-second timeout.

Repository settings updates require a token permitted to administer the current source repository. The workflow `GITHUB_TOKEN` usually cannot update these settings, even with `contents: write`. Optionally provide a fine-grained PAT with repository **Administration: write** as the `GH_REPO_TOKEN` Secret; classic PATs need appropriate repository access. The Action prefers `GH_REPO_TOKEN`, then falls back to `GITHUB_TOKEN`. Pass the Secret explicitly to the reusable workflow:

```yaml
secrets:
  GH_REPO_TOKEN: ${{ secrets.GH_REPO_TOKEN }}
```

For composite Action calls, set `env.GH_REPO_TOKEN` instead. This credential is filtered from project buildscript and Docker build environments. To disable the feature:

```yaml
update:
  sync_homepage: false
```

## GitHub license synchronization

`update.sync_license` defaults to `true`. During `check` and `build`, a GitHub repository in `package.yml.homepage` is queried via `GET /repos/{owner}/{repo}/license`. A valid API `license.spdx_id` takes precedence. If the API cannot identify the license (for example, `NOASSERTION`), `github.com/google/licensecheck` scans the returned LICENSE content. Fallback detection requires at least 90% coverage and one distinct license; it does not infer AND/OR relationships for multiple licenses.

When the detected license differs, the Action updates `package.yml.license`. The reusable workflow creates a separate `chore: sync upstream license to <license> [skip ci]` commit before image/version commits, including license-only PRs and direct updates. License-only changes do not bump versions or rebuild an existing Release. Tag/Release synchronization to the default branch also separates license and version commits. The composite Action exposes `license-changed`, `license`, and `license-file` (the package snapshot before version edits); its caller owns the separate commit.

Lookup timeouts, rate limits, network failures, missing licenses, uncertain detection, and license edit/snapshot failures preserve the existing value and continue subsequent build/publish work. The lookup is bounded to 10 seconds. Dry runs, publishing an existing LPK directly to a store, and the initial official-review pause do not query or edit licenses. The Action uses the workflow GitHub token by default; public repositories also support anonymous lookup.

Disable synchronization explicitly when required:

```yaml
update:
  sync_license: false
```

## Build Docker images from source and embed them

Source-only applications can build and ship their images inside an LPK v2 without pushing an application image to a registry. Define local image builds in `lzc-build.yml` and reference the same aliases in `lzc-manifest.yml`:

```yaml
# lzc-build.yml
images:
  app:
    dockerfile: upstream/Dockerfile
    context: upstream
    builder: local
```

```yaml
# lzc-manifest.yml
services:
  app:
    image: embed:app
```

Use Git/package versions and select the Docker toolchain:

```yaml
# .github/lazycat-action.yml
update:
  strategy: publish
  version_source:
    type: git
build:
  toolchains:
    - kind: docker
  run_buildscript: false
```

For the reusable workflow, set `toolchains: docker`. Checkout or prepare the source directory before the build, for example in a project buildscript with `run_buildscript: true`. `auto` builds Git-version projects on Tag, Release, manual, and scheduled events. It does not discover upstream source versions or bump the package version automatically. Keep locally built aliases out of the Action configuration's top-level `images` list, which manages registry updates. In mixed image checks, `embed:` targets are skipped while registry targets retain their normal behavior; an embedded target cannot be an image version source.

Docker and Buildx must be installed on the runner, with an OCI-capable builder (the `docker-container` driver is recommended). Composite Action callers should set up Buildx, for example with `docker/setup-buildx-action@v4`. Builds use `project.target_arch` (`amd64` by default, or `arm64`); cross-platform Dockerfile `RUN` steps need QEMU/emulation or a suitable native builder. The reusable workflow sets up Buildx and optional QEMU when Docker is selected. Dockerfile base images are fetched normally by BuildKit; no separate daemon pre-pull or application-image push is required.

The Action exports a full OCI image, embeds every layer with an empty upstream in `images.lock`, and checks platform, blob digests, rootfs diff IDs, and each complete layer tar/gzip stream before packaging. It does not use the CLI's Docker-save/local-pack implementation. Supported forms include `app: path/to/Dockerfile` and `dockerfile-content: |` with an optional `context`. Context defaults to the Dockerfile's directory, or the project root for inline content. Dockerfiles and contexts must stay within `project.root`, and file Dockerfiles must be inside their context. `builder` defaults to `local`; explicit remote builders, `upstream-match` layer deduplication, and unknown build fields are rejected.

The existing Release and private-store flow works with the embedded LPK and its verified SHA256. Official publication remains explicitly configured and subject to its existing lint/review gates. LPK v2 requires `package.yml.min_os_version: 1.5.0` or higher. See [the Docker source example](examples/docker-embed), which publishes GitHub Releases with both stores disabled; enable the private store and supply its Secrets when needed.

### Follow a pinned upstream image without losing offline installation

For a transparent repack, add `embedded_image: app` alongside `type: git` above. The alias must match `embed:app` and `lzc-build.yml.images.app`. Its tracked local Dockerfile must contain **only** `FROM registry.example.org/team/app:1.2.3@sha256:<64 lowercase hex digits>`; start with the matching `package.yml` version and target-platform digest. This opt-in requires `publish`, Docker, `run_buildscript: false` and no downgrades. Do not enable it for source builds or base images.

Use `operation: auto` on a branch with `schedule` or `workflow_dispatch` and no version override. The Action selects the highest stable `X.Y.Z` tag for the target platform, builds the full embedded LPK, then the reusable workflow commits the package and Dockerfile together. Use `dry-run: true` to preview. Unchanged runs reconcile existing assets; explicit builds, tags and releases verify the exact pin. A stale tag, changed digest for the same version, or downgrade stops publication. `release.github_repository` supplies notes, not version discovery.

## Deployment parameter validation

The Action validates `lzc-deploy-params.yml`, or the file selected by `deploy_params` in `lzc-build.yml`. Keep installation parameters in this separate file. Supported parameter types are `bool`, `lzc_uid`, `string`, and `secret`. Unsupported types or fields such as `enum` and `options` stop the run.

Validation covers YAML structure, duplicate fields and parameter IDs, field types, and translations. `locales` must reference declared parameters and supports only `name` and `description` translations. Boolean defaults accept `true`/`false`, quoted or unquoted; other defaults must be strings. `$random(...)` remains unchanged and is never evaluated in CI.

Existing sources are checked before image selection, delivery, or buildscript execution. The final LPK's `deploy_params.yml` is checked again, including generated files and existing LPKs supplied for publication. Errors identify the file, field position, and line without printing defaults. These checks apply to all builds and stores independently of official-store lint. [Deployment parameter specification](https://developer.lazycat.cloud/spec/deploy-params.html)

## Progress logs

The Action emits structured `log/slog` progress records without printing Secret values or protected build environment variables. A run identifies its execution mode (`docker-image`, `source-build`, `prebuilt-content`, or `store-publish`) and then reports the applicable stages:

- Docker discovery, candidate count, selected tag/version/digest/platform, delivery start, throttled layer progress, and delivery result.
- LPK buildscript start, package assembly, official lint, and the completed LPK path, size, and SHA256.
- Store target, verified publication artifact, equal-version skip, publication start, and publication result.

Project buildscript stdout and stderr are streamed live so native-tool failures remain visible. The Action reports the process exit code but does not print the buildscript body or protected environment values.

Local LPK validation errors include safe structured diagnostics when available. For example, a templated Manifest parse failure may report `upstream=INVALID_CONFIG`, `op=build.template_manifest`, `path=lzc-manifest.yml`, and a bounded `message="yaml: line 90: ..."`. A path is public only when it exactly matches a package, build, or Manifest file already confirmed during project inspection; runner paths, unknown paths, Unicode log separators, and suspected credential content are suppressed.

## Using the Skill

Ask an agent naturally, for example: “Inspect this LazyCat repository, create the GitHub workflows for versioned Release publishing to both stores, and preserve the Go Template Manifest.” The repository Skill inspects `package.yml`, `lzc-build.yml`, the configured Manifest, toolchain files, `.gitignore`, tracked `*.lpk` files, and existing `.github/` content. It creates or updates `.github/lazycat-action.yml` and the necessary `.github/workflows/*.yml`, then reports every changed file, verification result, unresolved decision, and required GitHub Secret name without reading Secret values.

The Skill pauses before generated project files when paths, image ownership, strategy, stores, or toolchains cannot be proven. For historical LPK migration it runs `git ls-files '*.lpk'`, reports the tracked count and total bytes, and shows a separate visible STOP immediately before deletion. Declining preserves all files. Approval removes only the inventoried files and adds `*.lpk`/output ignore rules; it never rewrites history or backfills old Releases without a separate request.

Publishing workflows explicitly map the Secrets required by each enabled store instead of relying only on `secrets: inherit`. Organization Secrets must authorize every newly added repository; Environment overrides Repository, and Repository overrides Organization for duplicate names.

For version-bearing releases, set `versioned-release-asset: true`. The verified build output remains the validation Artifact and the GitHub Release uses `<package-id>-v<version>.lpk`. The private store receives that verified Release Asset URL and SHA256. The official store uploads the same locally verified LPK bytes and SHA256, but it does not receive the GitHub Release URL.

Go Template Manifests are never evaluated. Standalone `if`, `else`, `end`, `with`, and `range` control lines are protected and restored exactly, including indentation and trim markers; inline expressions remain untouched. The edit fails closed on marker loss/collision, invalid protected YAML, ambiguous targets, or unexpected template changes, and verifies the control lines plus the real build before completion.

## Runner architecture and LazyCat target

The Action host and the LazyCat application target are separate:

| Concern | Supported value |
|---|---|
| Runner OS | Linux |
| Runner CPU | amd64 or arm64 |
| LazyCat target OS | Linux |
| LazyCat target CPU | `project.target_arch`; defaults to amd64, optionally arm64 |
| OCI inspection and copy platform | `linux/amd64` or `linux/arm64`, matching the project target |

An ARM64 self-hosted Runner uses the ARM64 Action binary. Build scripts still receive:

```text
LAZYCAT_TARGET_OS=linux
LAZYCAT_TARGET_ARCH=<project.target_arch>
LAZYCAT_TARGET_PLATFORM=linux/<project.target_arch>
```

The reusable workflow accepts a Linux Runner label:

```yaml
jobs:
  lazycat:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      runner: self-hosted-linux-arm64
      config: .github/lazycat-action.yml
    secrets: inherit
```

The label above is an example. Configure that label on your self-hosted Runner. Changing the Runner does not change the LPK target.

## Concepts

- `package.yml` holds the package ID, version, display metadata, and locales.
- `lzc-manifest.yml` holds the application routes and optional application or service images.
- `lzc-build.yml` points to the Manifest, content, and optional project `buildscript`.
- `.github/lazycat-action.yml` tells this Action which version source and image targets it owns.
- A Workflow Artifact is a CI result retained by GitHub Actions.
- A Release Asset is a public file attached to a GitHub Release.

The Action applies basic LPK lint by default. Set `stores.official.enabled: true` to apply the official LazyCat lint profile. Official mode also requires every configured runtime image to use `delivery.mode: lazycat`.

## Docker image application quick start

Consider an application with a database service named `db` and a visible Web service named `web`:

```yaml
# lzc-manifest.yml
application:
  subdomain: example
  routes:
    - /=http://web:8080/

services:
  db:
    # upstream: postgres:17
    image: registry.lazycat.cloud/acme/postgres:copy-id
  web:
    # upstream: ghcr.io/acme/example-web:v1.0.0
    image: registry.lazycat.cloud/acme/example-web:old
```

The Action never guesses that `web` is the main service. Configure both decisions explicitly:

- `update.version_source.image: web` means the selected `web` image version updates `package.yml.version`.
- `images[].target: service` and `service: web` mean the Manifest editor may change only `services.web.image`.

`db` is already stored in the LazyCat Registry but is not listed under `images`, so this automation leaves it unchanged.

Create `.github/lazycat-action.yml`:

```yaml
version: 1

project:
  root: .
  build_config: lzc-build.yml
  package_file: package.yml
  output: dist/example.lpk
  target_arch: amd64

update:
  strategy: pull
  allow_downgrade: false
  version_source:
    type: image
    image: web

build:
  run_buildscript: true

images:
  - id: web
    target: service
    service: web
    source: ghcr.io/acme/example-web
    channel: stable
    delivery:
      mode: lazycat

stores:
  official:
    enabled: true
    create_if_missing: false
    changelog_locales: [zh, en]
    retry:
      enabled: true
      max_attempts: 3
      initial_delay: 2s
      max_delay: 30s
      max_upload_timeout: 600s
  private:
    enabled: false
```

`allow_downgrade` defaults to `false`. After the version-source image tag is mapped to SemVer, the Action blocks a version lower than the current `package.yml.version` before image copying or file edits. Equal versions remain eligible for image-reference or digest refresh. Set it to `true` only for an intentional rollback.

Production defaults to `appstore.api.lazycat.cloud`; store the PAT as the `LZC_API_TOKEN` GitHub secret. Existing workflows may continue using their lzc-cli session token under `LAZYCAT_TOKEN`. Set `LZC_API_HOST` only to override the PAT API host.

Then add a scheduled and manual caller workflow:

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
    secrets: inherit
```

`strategy: pull` is the default. When a newer image exists, the workflow updates only the configured targets, builds and validates the LPK, uploads a Workflow Artifact, and opens or updates `lazycat/update-all`.

With `operation: auto`, `workflow_dispatch` builds a Git-version-source project (using `package.yml.version` when no version input is supplied) and checks an image-version-source project. An explicit manual version always builds. Tag pushes build; schedules build Git version sources and check image version sources. Explicit `operation: check` also builds for `version_source.type: git`, returning `operation: build` without requiring images. Tag and Release events still reject explicit `check`.

Use `image-id` to process one configured image:

```yaml
with:
  operation: check
  image-id: web
  config: .github/lazycat-action.yml
```

With `strategy: pull`, selecting a non-version-source image creates a reviewable Manifest change while keeping the current package version. Direct publish requires `image-id` to select the configured version-source image, because a GitHub Release needs a new application version.

## Channels

| Channel | Selection rule |
|---|---|
| `stable` | Highest valid non-prerelease SemVer by default; may opt into Docker Hub `updated` sorting |
| `beta` | Highest valid prerelease SemVer by default; may opt into Docker Hub `updated` sorting |
| `date` | Date-like tags mapped to stable SemVer; sort may be `semver` or Docker Hub `updated` |
| `nightly` | Newest regex-matched target-platform OCI image creation time |
| `custom` | Regex filtering with explicit `semver`, `created`, or `updated` sorting |

Stable example:

```yaml
channel: stable
tag_regex: '^v?\d+\.\d+\.\d+$'
exclude_regex: 'windows|arm64'
```

The filter must describe an evolving release family, not the currently observed version. For example, staying on v2 uses `tag_regex: '^v?2\.\d+\.\d+$'`; `tag_regex: '^2\.2\.0$'` pins one immutable tag and will never discover 2.2.1 or 2.3.0. Use an exact filter only for a mutable name such as `latest` with digest-based bumping, or when no automatic version updates are intentionally desired. Keep candidate filtering (`tag_regex`), version mapping (`version_regex`/`version_template`), and ordering (`sort`) separate.

Beta example:

```yaml
channel: beta
tag_regex: '^v?\d+\.\d+\.\d+-(alpha|beta|rc|preview)\.'
```

Date-tag example:

```yaml
channel: date
tag_regex: '^[0-9]{8}$'
version_regex: '^(?P<version>[0-9]{4})(?P<month>[0-9]{2})(?P<day>[0-9]{2})$'
version_template: '{version}.{month}.{day}'
```

`date` follows stable-channel SemVer ordering after applying the configured
regex/template mapping. Numeric SemVer core components are canonicalized after
template expansion, so `20260626` maps to `2026.6.26` and `20260101` maps to
`2026.1.1`. Existing templates that explicitly consume zero-padded captures,
such as `0*(?P<build>[1-9]\d*)`, remain supported.

Docker Hub update-time example:

```yaml
channel: stable
sort: updated
tag_regex: '^v?\d+\.\d+\.\d+$'
```

`updated` uses Docker Hub tag metadata `last_updated`. It is different from OCI `config.created`: moving or republishing an existing tag can change `last_updated` without rebuilding the image. Ties use mapped SemVer and then lexical tag order. This mode is explicit, Docker Hub-only, and never falls back to creation time. The normal `allow_downgrade: false` guard still applies if the newest-updated tag maps to a lower package version.

Nightly example:

```yaml
channel: nightly
tag_regex: '^nightly(-.*)?$'
```

Nightly versions are deterministic SemVer values derived from the selected target image creation time and digest:

```text
0.0.0-nightly.20260710153020.a1b2c3d4e5f6
```

### Mutable tags and automatic patch bumps

For an upstream that publishes only a mutable tag such as `latest`, opt into digest-based patch bumps:

```yaml
update:
  strategy: publish
  allow_downgrade: false
  version_source:
    type: image
    image: app
    bump: patch

images:
  - id: app
    target: service
    service: app
    source: ghcr.io/acme/app
    channel: custom
    sort: created
    tag_regex: '^latest$'
    delivery:
      mode: lazycat
```

The Action compares the selected target-platform digest with the currently delivered image. An equal digest retains the current package version and is a successful no-op by default; optional address-only mirror migration is described below. A changed digest increments only the patch component (`1.4.6` → `1.4.7`), delivers the new image, and follows the normal versioned Release/store path. The current package version must be strict stable SemVer without prerelease or build metadata. `bump: patch` cannot be combined with `allow_downgrade`, tag-to-version mapping, or a non-`custom`/non-`created` rule.

Mutable `direct`, `cnb`, and `mirror` references are digest-pinned so the previous state is durable. Mutable mirrors require `require_digest_match: true`. Official-store workflows must continue to use `delivery.mode: lazycat`. Dry-run performs the same digest comparison without copying or writing. `image-results` reports `currentDigest`, `sourceDigest`, `digestChanged`, `bump`, `previousVersion`, and `selectedVersion` for auditability.

For LazyCat delivery, the selected source digest is persisted in the Manifest's `upstream` comment and the remote copy uses that digest-pinned source reference. Subsequent runs compare the baseline without anonymously reading the private LazyCat Registry. A legacy LazyCat reference without a baseline performs one authenticated digest-pinned copy and compares the returned content-addressed reference; an external runtime performs one Registry migration copy without a version bump. A dry-run fails closed only for the legacy private-reference case where no read-only baseline exists yet.

Custom example:

```yaml
channel: custom
sort: created
tag_regex: '^edge-'
version_regex: '^edge-(?P<version>\d+\.\d+\.\d+)$'
version_template: '{version}'
```

`version_template` may reference every named capture from `version_regex`:

```yaml
version_regex: '^(?P<version>\d{8})\.0*(?P<build>[1-9]\d*)$'
version_template: '{version}.{build}.0' # 20260603.01 -> 20260603.1.0
```

The `version` group remains required. Unknown placeholders and expanded values that are not valid SemVer fail closed. When a regex/template mapping is configured, leading zeroes in the three numeric SemVer core components are removed before validation; prerelease and build identifiers remain subject to strict SemVer rules.

Registry discovery uses `github.com/google/go-containerregistry` with complete pagination. Both `max_tags` and `max_matching_tags` default to automatic discovery when omitted or set to `0`; a repository is not rejected merely for exceeding 10000 or 50000 tags. Each page is filtered with `tag_regex` and `exclude_regex`, and unique matching names are retained before ranking. Automatic discovery has a 10-minute overall deadline, a **32 MiB retained-state accounting budget** for names and pagination cursors, and a default 4 MiB tag-page response limit. This accounting budget is not a total process-memory bound. Exceeding a resource budget or encountering a pagination error fails instead of selecting from a partial list.

Optional positive `max_tags` and `max_matching_tags` remain hard safety caps, each at most `50000`; when both are positive, matching must not exceed raw. Raw caps count every returned record; matching caps count unique filtered names. Existing explicit caps still apply: omit them or set both to `0` to replace a manually raised count workaround with automatic discovery. For SemVer sorting, the Action ranks the complete filtered tag list before inspecting manifests, falling back past tags without `project.target_arch`. Never truncate the first/top N tags or treat Registry list order as update time. GHCR's standard tag list contains no timestamps. Docker Hub `sort: updated` uses tag `last_updated`, follows metadata pagination independently of repository count, and never substitutes image creation time. `created` sorting inspects every eligible target manifest. OCI indexes select `project.target_arch`; downgrade protection remains unchanged.

## Image delivery modes

### LazyCat Registry copy

```yaml
delivery:
  mode: lazycat
```

The Action sends the selected source reference to the LazyCat developer platform with `Platform` equal to `project.target_arch` (`amd64` by default, optionally `arm64`). The platform performs a remote Registry-to-Registry copy and returns the final `registry.lazycat.cloud/...` reference. Local Docker is not used for this copy.

This mode prefers a PAT in `LZC_API_TOKEN`; existing workflows may keep their legacy lzc-cli session token in `LAZYCAT_TOKEN`. `LZC_API_HOST` defaults to `appstore.api.lazycat.cloud` for PAT authentication and may be overridden. It is the only delivery mode accepted when `stores.official.enabled` is true.

### CNB Registry copy

```yaml
images:
  - id: web
    source: ghcr.io/example/web
    target: service
    service: web
    delivery: {mode: cnb, cnb_image: web}
  - id: api
    source: ghcr.io/example/api
    target: service
    service: api
    delivery: {mode: cnb, cnb_image: api}
```

Set GitHub Variable `CNB_REPO_SLUG_LOWERCASE` to an existing CNB repository such as `team/app`. Pass a CNB access token with artifact push and pull permissions as Secret `CNB_TOKEN`. The reusable workflow reads the variable and accepts the secret via `secrets`. For the composite Action pass both through `env`. Optional `CNB_DOCKER_REGISTRY` defaults to `docker.cnb.cool`. Inputs `cnb-repo-slug` and `cnb-docker-registry` override the corresponding variables. Use only a trusted registry host because it receives the token.

Following [CNB artifact path rules](https://docs.cnb.cool/en/artifact/docker.html#push-in-cloud-native-build), these images use independent paths `docker.cnb.cool/team/app/web` and `docker.cnb.cool/team/app/api` and can share tags. Omit `cnb_image` on one image to use `docker.cnb.cool/team/app` directly. Each name must be unique within the configuration.

The runner copies the selected platform image by digest through the Registry API, verifies the pushed tag and writes `path:tag@sha256:…` to the Manifest. No Docker daemon is needed. Dry runs and unchanged references skip the push. Ensure runtime clients can pull the image. The official store requires `lazycat`.

The runner reuses existing blobs. For large layers on the CNB host it starts at 8 MiB per request, grows on fast acknowledgements and shrinks on slow responses or HTTP 413 (1–16 MiB window). If a response is lost, it queries the upload position before resending data. A new run can reuse completed blobs, not a previous run’s partial upload. No workflow changes are required.

To keep slow uploads from stalling the source download, the runner first verifies compressed layers of 64 MiB to 1 GiB in private temporary storage when available. Budget up to 1 GiB per active layer. Other sizes stream directly. An interrupted adaptive transfer can reopen the same source digest once without resending confirmed bytes to CNB.

For `IMAGE_COPY_FAILED`, check the failing stage and HTTP status (when available) in the Actions log. An empty `CNB_REPO_SLUG_LOWERCASE` usually means the path was not set as a **Variable**. You can also pass the path directly via `cnb-repo-slug`. Keep `CNB_TOKEN` in Secrets.

### Configurable Registry mirror

```yaml
delivery:
  mode: mirror
  require_digest_match: true
```

When `image_template` is omitted, Docker Hub uses `docker.1ms.run` and GHCR uses `ghcr.1ms.run`. Existing configurations may keep a hand-written `image_template`; without an environment override it remains unchanged. Templates support `{tag}`, `{digest}`, and `{source}`. With `require_digest_match: true`, the Action inspects the mirror image for the configured target platform and requires its digest to match the source digest before editing the Manifest.

Mirror verification never copies an image: failures use `MIRROR_VERIFICATION_FAILED`, while LazyCat and CNB Registry copy failures use `IMAGE_COPY_FAILED`.

The reusable workflow automatically reads GitHub Repository/Organization Variables named `LAZYCAT_DOCKER_MIRROR`, `LAZYCAT_GHCR_MIRROR`, and `LAZYCAT_REGISTRY_MIRRORS`. Undefined Variables resolve to an empty string and safely fall back. Optional workflow inputs can override those Variables for one caller:

```yaml
with:
  docker-mirror: mirror.example/docker
  ghcr-mirror: mirror.example/ghcr
  registry-mirrors: quay.io=mirror.example/quay,registry.example.com=mirror.example/registry
```

The Composite Action accepts `docker-mirror`, `ghcr-mirror`, and `registry-mirrors` inputs and falls back to equivalent job/step environment variables; composite metadata cannot access the GitHub `vars` context. A caller that wants Repository/Organization Variables maps them in its own workflow, for example `docker-mirror: ${{ vars.LAZYCAT_DOCKER_MIRROR }}` under `with`. Values are Registry/path prefixes without a URL scheme. Precedence is reusable/composite input (including a caller-mapped GitHub Variable), composite environment, existing `image_template`, then the built-in Docker Hub/GHCR default. Missing or empty values are not errors. Other registries require an entry in `LAZYCAT_REGISTRY_MIRRORS`.

For a mutable image version source using `bump: patch`, `migrate_on_mirror_change: false` is the backward-compatible default: an unchanged digest retains the current runtime reference even if the configured mirror changes. Opt in per image under `images[].delivery`:

```yaml
delivery:
  mode: mirror
  require_digest_match: true
  migrate_on_mirror_change: true
```

With migration enabled, the next image check updates the Manifest when the mirror registry or repository path changes, even if the digest is unchanged. The current reference must already be digest-pinned; its persisted digest is the baseline, so the old mirror need not be reachable. The new mirror must pass target-platform and source-digest verification before any Manifest edit. An address-only migration keeps the application version, and dry-run reports the change without writing files. Existing Release assets and store versions are not replaced; publishing an updated LPK to installed applications requires a separate application version. The option requires `require_digest_match: true` and is valid only for mirror delivery. Ordinary versioned-tag reference updates keep their existing behavior.

For migration, mirror delivery can recover an omitted `source` from the Manifest's `upstream` comment or from a known built-in/configured mirror reference. For example, `docker.1ms.run/acme/api:v1` recovers `docker.io/acme/api`. The Action does not rewrite `.github/lazycat-action.yml`; if the upstream cannot be recovered unambiguously, it fails before querying a Registry or editing the Manifest.

### Direct source image

```yaml
delivery:
  mode: direct
```

The Manifest uses the selected source image directly. The Action performs no copy. Use this for a private store or a deployment that intentionally relies on an external Registry or image accelerator.

`direct`, `cnb`, and `mirror` are rejected when official-store mode is enabled. They are intended for non-official distribution.

## Does the Runner need Docker?

| Scenario | Docker requirement |
|---|---|
| Inspect public OCI tags and manifests | No |
| CNB image copy | No |
| LazyCat remote image copy | No |
| Direct or mirror reference update | No |
| Authenticate the reusable workflow to a private source Registry | Docker CLI is required; GitHub-hosted Linux Runners include it |
| Run your own Docker buildscript | Docker is required |
| Execute x64 Dockerfile `RUN` steps on an ARM64 Runner | Docker Buildx and QEMU are required |

Select the Docker toolchain only when the project buildscript needs it:

```yaml
with:
  toolchains: docker
  enable-qemu: true
```

For private source Registry inspection, add these repository secrets:

```text
REGISTRY=ghcr.io
REGISTRY_USERNAME=<username>
REGISTRY_PASSWORD=<token or password>
```

The reusable workflow runs `docker/login-action`, which writes Docker credentials used by the OCI client. These credentials authenticate Action-side inspection. LazyCat's remote `CopyImage` API has no source Registry credential fields in the lzc-cli 2.0.9 contract, so a private source used with `mode: lazycat` must also be pullable by the developer platform.

## Authentication

LazyCat image copy and official LPK publishing prefer a PAT:

```text
LZC_API_TOKEN=your-personal-access-token
```

The production defaults are:

```text
LZC_API_HOST=appstore.api.lazycat.cloud
LZC_APPSTORE_COS_DOMAIN=dl.lazycat.cloud
```

Existing workflows may instead keep their lzc-cli session token under the historical name:

```text
LAZYCAT_TOKEN=your-existing-lzc-cli-session-token
```

The two variables select different authentication protocols; they are not aliases. `LZC_API_TOKEN` sends requests under `/sdk/v3/developer` with `X-API-Token`. `LAZYCAT_TOKEN` preserves the legacy developer endpoints and `X-User-Token` session authentication. When both are set, `LZC_API_TOKEN` wins. `LZC_API_HOST` applies to the PAT API and defaults to `appstore.api.lazycat.cloud`. `LZC_APPSTORE_COS_DOMAIN` is used only for anonymous `skip_if_version_exists` lookups, and credentials are never sent to that domain. Domain overrides contain only a host name, without a scheme or path.

The reusable workflow passes `LZC_API_TOKEN` and `LAZYCAT_TOKEN` separately so the nested Action can preserve their protocol semantics. It does not create, copy, or synchronize GitHub Secrets. Historical callers can keep only `LAZYCAT_TOKEN`; new callers should configure only `LZC_API_TOKEN`. Direct composite and local callers use the same precedence. Never put either credential in repository configuration, normal workflow inputs, or logs. Project build scripts do not receive either variable.

## Release and store changelogs

The composite Action and reusable workflow resolve one `changelog` for the GitHub Release and both stores, including automatic image updates, manual/tag builds, and store reconciliation.

```yaml
# .github/lazycat-action.yml
release:
  use_github_release_notes: true
  store_changelog_format: plain
  # Optional: override the upstream repository inferred from package.yml.homepage.
  # github_repository: owner/repo
  changelog_template: |
    {{.Name}} {{.Tag}}
    {{if .ReleaseNotes}}
    {{.ReleaseNotes}}
    {{else}}
    Updated to {{.Version}}.
    {{end}}
```

| Parameter | Default | Meaning |
|---|---|---|
| `release.use_github_release_notes` | `true` | Reuse matching Release-event notes or automatically query exact-version GitHub Releases. Set `false` to skip both and use the template alone. |
| `release.github_repository` | Inferred | `owner/repo` or a GitHub repository URL. Defaults to a GitHub `package.yml.homepage`, then the current GitHub Actions repository. Set this when the homepage is a product website or points to a different repository. |
| `release.store_changelog_format` | `plain` | Store notes: `plain` converts Markdown to text; `markdown` preserves the source. Only store submissions are affected. |
| `release.changelog_template` | Release notes, otherwise `Release <version>` | Go `text/template` used when the explicit `changelog` input is empty. |
| `changelog-template` input | Empty | Per-run template override, supported by both entry points. Overrides `release.changelog_template`. |
| `changelog` input | Empty | Literal final text. Overrides templates and all automatic Release-note lookup; template syntax in this input stays literal. |
| `changelog` output | Resolved text | Source Markdown for the GitHub Release and JSON result; converted at the store submission boundary. |

Template variables are `{{.Version}}` (application SemVer without `v`), `{{.Tag}}` (actual Release tag, including component prefixes), `{{.PackageID}}`, `{{.Name}}`, `{{.Homepage}}`, `{{.Repository}}` (resolved `owner/repo`), `{{.ReleaseNotes}}`, and `{{.ReleaseURL}}`. `ReleaseNotes` and `ReleaseURL` are empty when no usable Release is found or automatic lookup is disabled. Standard Go template conditionals and functions are supported; Release bodies are inserted as literal text and are never evaluated as templates.

Precedence: an explicit `changelog` wins. Otherwise, use the `changelog-template` input, then `release.changelog_template`, then the default template. When enabled, template data prefers a nonempty body from the matching Release event, then queries the selected repository for the exact application tag, `v<version>`, and `<version>` in that order (duplicates are skipped). It never uses `latest` or notes for another version. Missing, empty, draft, inaccessible, or failed API results leave `ReleaseNotes` empty and use the template fallback; a whitespace-only rendered template falls back to `Release <version>`. Invalid templates fail configuration validation. Multiline Markdown is preserved. API queries use `GH_REPO_TOKEN` when supplied, otherwise `GITHUB_TOKEN`; a private upstream must be readable by that token.

When the actual publication tag has a same-version Release in the current GitHub Actions repository containing the expected application LPK (`<package-id>-v<version>.lpk` or the configured legacy output filename), its body is treated as final text and reused without another template pass. This applies to both API lookups and Release events and prevents duplicate headings during store reconciliation. A manually authored Release without that LPK still supplies raw template data. Explicit `changelog` and per-run `changelog-template` inputs override final-body reuse; set `use_github_release_notes: false` to always use the configured template. Resolved notes, explicit changelogs, and template source are limited to 64 KiB of UTF-8 text so they can be forwarded safely as Action inputs. Oversized automatic Release bodies use the template fallback. Leading indentation and trailing newlines are preserved.

Stores receive plain text by default: headings and emphasis lose their markup, lists keep their items, links become `label (URL)`, and GitHub alerts such as `[!IMPORTANT]` become `IMPORTANT:`. Code keeps its contents without fences; HTML tags and script/style contents are omitted. Conversion runs at submission for automatic notes, templates, explicit `changelog`, and reconciliation. GitHub Releases and the shared output retain source Markdown so retries never flatten it twice. Set `release.store_changelog_format: markdown` to preserve store Markdown. Both source and converted text are limited to 64 KiB; whitespace-only converted text falls back to `Release <version>`.

To disable automatic GitHub note detection while keeping your own update text:

```yaml
release:
  use_github_release_notes: false
  changelog_template: 'Updated to {{.Version}}.'
```

A caller can override the template for one run:

```yaml
with:
  changelog-template: |
    {{if .ReleaseNotes}}{{.ReleaseNotes}}{{else}}Release {{.Version}}{{end}}
```

## Pull request and Release workflows

### Safe default: PR, then publish after merge

Use the scheduled workflow above with `strategy: pull`. Add a second caller for the default branch:

```yaml
name: Publish merged LazyCat update

on:
  push:
    branches: [main]

permissions:
  contents: write
  pull-requests: write

jobs:
  lazycat:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      operation: auto
      config: .github/lazycat-action.yml
    secrets: inherit
```

After the update PR is merged, the default-branch run rebuilds the LPK. If `v<package version>` has no Release, the workflow creates it and uploads the LPK. Existing same-name assets are reused only when GitHub reports the same SHA256 digest; a different digest fails the run.

### Direct publish

Set:

```yaml
update:
  strategy: publish
```

A successful scheduled or manual image check commits only the managed package and Manifest files with `[skip ci]`, pushes the current branch, creates `v<version>`, and uploads the LPK to a GitHub Release. An existing tag is never moved. If it points to another commit, the workflow fails.

Direct publish creates the Git commit, tag, GitHub Release, and Release Asset. If a store is enabled, the reusable workflow then submits the verified LPK to that store. Store publishing never runs for `strategy: pull`.

Before an automatic scheduled or manually dispatched direct publish, an enabled official store is queried through the authenticated developer API for an exact version awaiting review. For an image version source, `stores.official.continue_if_newer_version` defaults to `true`: the real image check selects the latest candidate and compares it before mirror verification, LazyCat delivery, or file edits. For mutable `bump: patch` sources, the candidate application version is planned from the persisted source digest: an unchanged digest keeps the current version and a changed digest selects the next patch. The run pauses when the waiting-review version is equal to or newer than that candidate; if the candidate is newer, the same selection continues through automatic update and publication. Immediately before official upload, the reusable workflow repeats the authenticated comparison against the final verified LPK version so a review created during build/Release work cannot bypass the gate. Set the option to `false` to restore the conservative behavior of pausing for every pending review. A pause reports `official-review-pending: true` plus `official-review-version`; the initial pause stops application updates, Release creation, and store reconciliation. A final recheck pause stops official uploads and review submissions. The independent keep-alive step can still record the run. Plain Git sources pause for any pending review. For `type: git` with a pinned `embedded_image`, explicitly set `stores.official.continue_if_newer_version: true` to compare the discovered stable image version before editing files and the verified LPK again before official upload. Only a strictly newer version continues. Omitted or false keeps the conservative Git behavior. Invalid/non-SemVer comparisons, authentication errors, and remote failures fail closed. Explicit operations, dry runs, pull-request updates, and Tag/Release publication keep their existing behavior.

## GitHub Release cleanup

The reusable workflow automatically cleans old GitHub Releases after successful publication. Cleanup is enabled by default and retains the newest **1000 published releases**, ordered by publication time; prereleases count, drafts do not.

```yaml
release:
  cleanup:
    enabled: true
    keep_latest: 1000
```

Set `enabled: false` to disable cleanup, or change `keep_latest` to another positive integer. Cleanup targets `release-repository`, or the current repository when omitted, using the publication token. It preserves the current tag's Release, GitHub's latest Release, all drafts, and all Git tags; protected releases can increase the retained total. Deleting a Release also deletes its GitHub assets. Neither store's independently retained versions are modified.

Dry runs, PRs, pending official review, and failed publication do not trigger cleanup. A cleanup failure is visible but does not undo publication. Composite Action callers receive `release-cleanup-enabled` and `release-keep-latest`; their caller-owned lifecycle must perform cleanup itself.

## Store publishing

Store publication happens only after the workflow has uploaded or safely reused a GitHub Release Asset and confirmed its GitHub-reported SHA256. Projects with no `services` or `images`, including static Web and Exec applications, use the same store flow.

### LazyCat official developer platform

Enable official lint and publishing:

```yaml
update:
  strategy: publish
  version_source:
    type: git

stores:
  official:
    enabled: true
    continue_if_newer_version: true
    skip_if_version_exists: true
    create_if_missing: true
    changelog_locales: [zh, en]
    retry:
      enabled: true
      max_attempts: 3
      initial_delay: 2s
      max_delay: 30s
      max_upload_timeout: 600s
    application:
      language: zh
      name: Example App
      brief: A focused workspace for collaborative agents
      description: A longer store description shown on the application page.
      keywords: agents, collaboration, workspace
      source: https://github.com/acme/example
      source_author: acme
      support_pc: true
      support_mobile: true
      screenshot_pc_files:
        - .github/screenshots/pc-1.png
        - .github/screenshots/pc-2.png
      screenshot_mobile_files:
        - .github/screenshots/mobile-1.png
        - .github/screenshots/mobile-2.png
        - .github/screenshots/mobile-3.png
```

`create_if_missing: false` publishes only to an application that already exists. When creation is enabled, `application.name` defaults to `package.yml.name`; `language` defaults to `zh`. Official mode enforces the lzc-cli-compatible preferences, including official locales, an icon no larger than 200 KB, SemVer metadata, and LazyCat Registry runtime images. General compatibility warnings such as an unknown `container_name` remain visible but do not block the build. Only warnings classified as official-store warnings block official publication, and they never block a private-only workflow. Any configured `direct`, `cnb`, or `mirror` image makes configuration fail before publishing.

The application-information fields are optional. Adding `brief`, `description`, `keywords`, either support flag as true, or either screenshot list enables authenticated first-submission state detection through the developer API; `language`, `name`, `source`, and `source_author` alone retain create-only behavior. Both support flags default to false. The Action does not infer first submission from the public catalog. It distinguishes a missing application, an application whose information is incomplete, approved information, and an existing pending review. Approved information is not uploaded again. A pending review fails closed before any LPK or screenshot upload.

Screenshot files must already be committed and pushed to a ref the workflow will checkout. An agent may use `agent-browser` to capture project-confirmed desktop and mobile views, save them under a directory such as `.github/screenshots/`, and then run this Action. The Action never downloads screenshots from remote URLs. Desktop support requires 2-8 files and mobile support requires 3-8 files. Inputs must be PNG or JPEG, at most 15 MiB, and between 320 and 3840 pixels in both dimensions. Each image is center-cropped to 16:9 and uploaded as PNG. Paths outside `project.root`, symbolic links, non-regular files, and unsafe filenames are rejected. Safe failures include the repository-relative screenshot path and an allowlisted reason without exposing runner paths or credentials.

`skip_if_version_exists: true` performs an anonymous exact-package lookup after the LPK is verified. An equal version succeeds with `published: false`, `skipped: true`, and `skipReason: version-already-online`. When both values are valid SemVer, an online version newer than the candidate is also skipped with `skipReason: online-version-newer` while `update.allow_downgrade: false`; explicit `allow_downgrade: true` permits the rollback submission. Non-SemVer values use exact equality only and are never ordered lexically. Skips happen without resolving a developer token or submitting the LPK. The anonymous lookup makes up to three attempts with exponential backoff for status-less connection failures, HTTP 429, and HTTP 5xx. Not-found continues publishing; other errors or retry exhaustion stop the operation. The option defaults to `false`, and `dry-run` remains network-free.

When `LZC_APPSTORE_COS_DOMAIN` is set, that lookup uses the configured COS domain; otherwise it uses the production catalog.

LPK upload timeout starts at 30 seconds and doubles on each retry, capped by `stores.official.retry.max_upload_timeout` (default `600s`, minimum `30s`). The default three attempts allow 30, 60, and 120 seconds; additional attempts allow 240, 480, then 600 seconds. A custom cap such as `90s` gives 30, 60, 90, 90 seconds. This timeout is separate from the backoff wait (`initial_delay`/`max_delay`). Application checks and review submission retain their existing timeouts; caller cancellation/deadlines still stop the upload.

Official publishing always uploads the verified local LPK file as multipart data; it never sends the GitHub Release URL to the official platform. A recovered Release Asset is first downloaded beneath the project root and revalidated.

Official retry defaults to `enabled: true` with three total attempts (the initial request plus up to two retries), exponential backoff with full jitter, `initial_delay: 2s`, and `max_delay: 30s`. Set `enabled: false` to disable retries. You can set only `max_attempts` to customize the attempt limit without an explicit enable flag. `max_attempts` includes the initial attempt and accepts 2-10 when enabled. `initial_delay` and `max_delay` use Go duration syntax. A safe retry before review repeats the application existence check and reopens the LPK, while credentials are resolved once. Upload/check failures may retry status-less connection/TLS/reset errors, HTTP 429, and HTTP 5xx. Review creation retries only HTTP 429; a review network failure or 5xx is returned without replay because the server may already have accepted the non-idempotent request. Cancellation, deadline expiry, authentication/permission failures, NotFound, integrity failures, HTTP 400, and other 4xx responses are not retried.

Failures identify the safe stage as `store.official.upload` or `store.official.review`. The Action never prints a raw upstream response body. For valid JSON failures it may display a normalized, bounded `message`, `msg`, string `error`, or nested `error.message`/`error.msg`; suspected credential content is suppressed. In a dual-store reusable workflow, an official failure becomes a warning and `store-results.official.failureReason: official-publish-failed` after the private result is preserved. An official-only workflow remains strict and fails. If the official store is disabled, official lint blocking, precheck, credentials, and publication do not run.


### MiaoMiao private store

Configure the application metadata without putting credentials in the repository:

```yaml
stores:
  official:
    enabled: false
  private:
    enabled: true
    skip_if_version_exists: true
    name: Example App
    summary: Published from CI
```

Add these GitHub secrets:

```text
APPSTORE_URL=https://store.example.com
APPSTORE_TOKEN=lcst_...
APP_ID=42
PRIVATE_STORE_GROUP_CODES=ABC123,LATE23
```

`APP_ID` and `PRIVATE_STORE_GROUP_CODES` are optional. Group codes are access credentials: store them as a GitHub Secret, comma-separated. They are used only by the anonymous latest-version lookup, sent through the toolkit's default `X-Group-Codes` header, and never written to Action inputs, outputs, summaries, or result JSON. The toolkit removes Cookie jars and rejects redirects so group codes are not forwarded to another origin.

With `skip_if_version_exists: true`, the Action queries the exact package through the public Miaomiao latest-version API before reading `APPSTORE_TOKEN`. Equal and newer-online SemVer versions follow the same `version-already-online` / `online-version-newer` rules as the official store, independently per store. Status-less connection failures, HTTP 429, and HTTP 5xx are retried up to three attempts with exponential backoff. Not-found continues publishing; other errors or retry exhaustion stop the operation. Without `APP_ID`, real publication searches by exact `packageId` and creates a new application when none exists. Since v1.3.9, display names do not establish package identity: single-instance and multi-instance packages may have the same name without sharing a store entry. To retain the historical cross-package migration behavior, explicitly set `stores.private.resolve_by_name: true`. Only this opt-in enables the authenticated `GET /api/v1/apps/by-name?name=...` fallback with `stores.private.name`; its unique writable exact-name result may have a different historical `packageId`. A 404 creates a new application, while ambiguity or authorization errors stop. Enable this only for an intentional migration, never for distinct packages with a shared name. If `APP_ID` is present, the client always verifies that the application's `packageId` matches the LPK before adding a version.

### Release/store reconciliation

Scheduled or manually dispatched `publish` workflows also reconcile GitHub Releases with both stores. If image inspection is unchanged but the current version has no Release or exact versioned asset, the reusable workflow performs a recovery build, verifies the LPK, and creates the missing Release/asset. If the exact `<package-id>-v<version>.lpk` already exists but a store lacks that version, it downloads the asset beneath the project root, verifies the GitHub `sha256:` digest and local SHA256, then submits those same bytes. A store already reporting the version is skipped, and the workflow never guesses another file or version.

### GitHub Secret scope and precedence

The reusable workflow reads ordinary GitHub Actions Secrets by name, regardless of whether they are defined for the organization or the repository. Organization Secrets must grant the current repository access through their repository policy.

When the same Secret name exists at multiple levels, the most specific value wins: an Environment Secret takes precedence over a Repository Secret, and a Repository Secret takes precedence over an Organization Secret. For example, a repository-level `APPSTORE_URL` overrides an organization-level `APPSTORE_URL`. Use organization Secrets for shared defaults and repository Secrets only for intentional per-repository overrides. Do not define the same name at several levels unless that override is deliberate.

The Action sends JSON to `POST /api/v1/apps` for a new application or `POST /api/v1/apps/{APP_ID}/versions` for an external version. Both `downloadUrl` and the confirmed 64-character lowercase `sha256` are required. The reusable workflow passes the SHA verified against GitHub to the publish operation, which recomputes the local LPK and rejects any mismatch. The URL must be a real `https://github.com/<owner>/<repo>/releases/download/...` asset URL. The store can record the supplied checksum without downloading the LPK merely to recompute it. The same version and SHA256 is returned as an idempotent existing result; different content under the same version fails.

The private store supports Docker `lazycat`, `direct`, `cnb`, and `mirror` delivery, plus applications with no Docker images. `direct`, `cnb`, and `mirror` applications are intentionally not publishable to the official store.

## Tag and release builds for static, Exec, Go, Rust, and TypeScript projects

Projects without Docker services use Git as the version source:

```yaml
update:
  strategy: pull
  version_source:
    type: git
```

Choose either a tag-triggered workflow or a release-triggered workflow. Enabling both for the same tag causes two builds.

Tag trigger:

```yaml
name: Build tagged LPK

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
    secrets: inherit
```

Release trigger:

```yaml
name: Build released LPK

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
      toolchains: node
      node-package-manager: pnpm
    secrets: inherit
```

For an ordinary `v<version>` tag, the Action removes the leading `v`. When an explicit version is supplied, a matching SemVer event tag is preserved. A component tag such as `client-v0.1.38` or `server-v0.1.44` must end with the matching `-v<version>` suffix; the Action preserves that event tag as the Release identity and rejects an unrelated suffix or version mismatch. Without an explicit version, event tags must use canonical `v<version>`. The Action updates `package.yml.version`, runs the project buildscript, builds and reopens the LPK, lints it, computes SHA256, and uploads it to the matching Release. If the tag/release checkout changed `package.yml`, the workflow synchronizes that file to the default branch after a successful asset upload.

### TypeScript static Web build

`lzc-build.yml`:

```yaml
buildscript: ./scripts/build.sh
contentdir: ./dist/content
```

`scripts/build.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail
npm ci
npm run build
rm -rf dist/content
mkdir -p dist/content
cp -R web-dist/. dist/content/
```

Use `toolchains: node` and either pass `node-version` or commit `.node-version`.

If `.github/lazycat-action.yml` also declares `build.toolchains`, its toolchain kinds must match the reusable workflow input. Explicit versions must match when both places provide one.
`build.toolchains[].version` is supported only for `go`, `node`, and `rust`; omit it for `docker`.

### Go Exec build

```bash
#!/usr/bin/env bash
set -euo pipefail
mkdir -p dist/content
CGO_ENABLED=0 \
GOOS="${LAZYCAT_TARGET_OS}" \
GOARCH="${LAZYCAT_TARGET_ARCH}" \
go build -trimpath -ldflags='-s -w' -o dist/content/app ./cmd/app
```

Use `toolchains: go` and either pass `go-version` or keep the Go version in `go.mod`.

### Rust Exec build

```bash
#!/usr/bin/env bash
set -euo pipefail
cargo build --release --target x86_64-unknown-linux-gnu
mkdir -p dist/content
cp target/x86_64-unknown-linux-gnu/release/example dist/content/app
```

Use `toolchains: rust`. Pass `rust-toolchain`, or commit a `rust-toolchain.toml` with a `toolchain.channel` value. The reusable workflow installs both `x86_64-unknown-linux-gnu` and `aarch64-unknown-linux-gnu`; the buildscript selects the triple matching `LAZYCAT_TARGET_ARCH` and provides any required cross-linker.

### Docker buildscript

```bash
#!/usr/bin/env bash
set -euo pipefail
docker buildx build \
  --platform "${LAZYCAT_TARGET_PLATFORM}" \
  --load \
  -t example-build:local .
```

Use `toolchains: docker`. On ARM64, keep `enable-qemu: true` if Dockerfile build stages execute x64 programs.

Complete copyable files are under [`examples/`](examples/):

- [`docker-stable-lazycat`](examples/docker-stable-lazycat/.github/lazycat-action.yml) and [`docker-mirror`](examples/docker-mirror/.github/lazycat-action.yml)
- [`go-exec`](examples/go-exec/.github/workflows/lazycat.yml) and [`rust-exec`](examples/rust-exec/.github/workflows/lazycat.yml)
- [`typescript-static`](examples/typescript-static/.github/workflows/lazycat.yml) and [`typescript-exec`](examples/typescript-exec/.github/workflows/lazycat.yml)
- [official and private stores together](examples/stores/.github/workflows/lazycat.yml)

The examples do not map `LAZYCAT_TOKEN` by default. New callers use `LZC_API_TOKEN`; add the legacy Secret only when an existing workflow still depends on an lzc-cli session token and has not migrated to PAT authentication. Do not map both credentials as a generic fallback.

The TypeScript Exec example expects `@yao-pkg/pkg` in the committed lockfile and demonstrates the default `amd64` target with `node22-linux-x64`. TypeScript static assets are architecture-neutral. Go, Rust, TypeScript Exec, and Docker builds must honor `LAZYCAT_TARGET_ARCH`/`LAZYCAT_TARGET_PLATFORM`; projects opting into arm64 need matching toolchains and packaged runtimes.

## Static and Exec Manifests can have no services

Static Web:

```yaml
application:
  subdomain: example
  routes:
    - /=file:///lzcapp/pkg/content
```

Exec:

```yaml
application:
  subdomain: example
  routes:
    - /=exec://8080,/lzcapp/pkg/content/app
```

These projects do not need an `images` section. Their version comes from the tag or release.

## Outputs

| Output | Meaning |
|---|---|
| `operation` | Resolved `check`, `build`, `publish-official`, or `publish-private` operation |
| `changed` | Managed project files changed |
| `package-id` | LazyCat package ID |
| `package-file` | Absolute `package.yml` path |
| `manifest-file` | Absolute Manifest path |
| `version` | Normalized SemVer without a leading `v` |
| `tag` | Matching event tag when an explicit version is supplied; otherwise normalized `v<version>` |
| `lpk-path` | Absolute built LPK path inside the job |
| `sha256` | Lowercase 64-character LPK SHA256 |
| `download-url` | Verified GitHub Release Asset URL when released |
| `changelog` | Resolved release and store update notes |
| `image-results` | JSON array of selected and delivered images |
| `store-results` | JSON object containing official/private publication results |
| `official-store-enabled` | Official store is enabled in configuration |
| `official-review-pending` | Automatic direct publication paused because an official review is in progress |
| `official-review-version` | Exact version currently awaiting official review, when present |
| `private-store-enabled` | Private store is enabled in configuration |
| `update-strategy` | `pull` or `publish` |
| `release-cleanup-enabled` | Whether GitHub Release cleanup is enabled; defaults to `true` |
| `release-keep-latest` | Number of newest published Releases to retain; defaults to `1000` |
| `channel` | Channel of the version-source image |
| `result-file` | Complete secret-free JSON result path |
| `runner-arch` | `amd64` or `arm64` |
| `target-platform` | `linux/amd64` by default, or `linux/arm64` when `project.target_arch: arm64` |

Example `image-results` item:

```json
{
  "id": "web",
  "target": "service",
  "service": "web",
  "platform": "linux/amd64",
  "tag": "v2.0.0",
  "sourceRef": "ghcr.io/acme/example-web:v2.0.0",
  "sourceDigest": "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  "deliveryMode": "lazycat",
  "deliveredRef": "registry.lazycat.cloud/acme/example-web:copy-id",
  "copied": true,
  "copyResult": {
    "sourceImage": "ghcr.io/acme/example-web:v2.0.0",
    "platform": "amd64",
    "lazyCatImage": "registry.lazycat.cloud/acme/example-web:copy-id",
    "finished": true
  }
}
```

Normal runs write `.lazycat-action/result.json`. Action dry runs return `result-file` in a private temporary directory on the runner; local `plan` writes no result file. Tokens, passwords, cookies, and authorization headers are not written to outputs or summaries.

Example `store-results`:

```json
{
  "official": {
    "published": true,
    "skipped": false,
    "created": false,
    "packageId": "cloud.lazycat.example",
    "version": "1.2.3",
    "onlineVersion": "1.2.2",
    "uploadUrl": "/developer/uploads/example.lpk",
    "sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
  },
  "private": {
    "published": true,
    "skipped": false,
    "created": false,
    "existing": false,
    "appId": "42",
    "versionId": "56",
    "packageId": "cloud.lazycat.example",
    "version": "1.2.3",
    "onlineVersion": "1.2.2",
    "downloadUrl": "https://github.com/acme/example/releases/download/v1.2.3/app.lpk",
    "sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
  }
}
```

When an equal online version is found, the selected store result instead contains `published: false`, `skipped: true`, and matching `version`/`onlineVersion`; no write credentials or submission endpoint are used.

## Artifact versus Release Asset

- Every non-empty build result is uploaded as a Workflow Artifact for CI inspection.
- Pull-request mode stops after the Artifact and PR.
- Release flows also attach the LPK to a GitHub Release and return `download-url`.
- Private-store publishing uses the confirmed Release Asset URL plus local SHA256, so the store can trust the provided digest without downloading the file just to compute it.

## Dry run

```yaml
with:
  operation: check
  config: .github/lazycat-action.yml
  dry-run: true
```

Dry run selects versions and reports planned references without copying images, editing project files, running the buildscript, creating a PR, or creating a Release.

See the [design specification](docs/superpowers/specs/2026-07-10-lazycat-github-action-design.md) for the complete target behavior.
