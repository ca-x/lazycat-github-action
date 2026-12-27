# Configuration reference

## GitHub Release retention

`release.cleanup.enabled` defaults to `true`; set `false` to disable GitHub Release cleanup. `release.cleanup.keep_latest` defaults to `1000` and must be a positive integer. These settings affect the reusable workflow's resolved publication repository only, not upstream Docker tags or store retention. See the [workflow lifecycle and protection rules](workflows.md#github-release-cleanup).

## Core shape

```yaml
version: 1
project:
  root: .
  build_config: lzc-build.yml
  package_file: package.yml
  output: dist/application.lpk
  target_arch: amd64
update:
  strategy: pull
  allow_downgrade: false
  version_source:
    type: image
    image: web
release:
  use_github_release_notes: true
  store_changelog_format: plain
  changelog_template: "{{if .ReleaseNotes}}{{.ReleaseNotes}}{{else}}Release {{.Version}}{{end}}"
build:
  toolchains:
    - kind: go
      version: 1.25.x
  run_buildscript: true
images: []
stores:
  official:
    enabled: false
    continue_if_newer_version: true
    skip_if_version_exists: false
    retry:
      enabled: true
  private:
    enabled: false
    skip_if_version_exists: false
```

Unknown fields fail validation. Paths must remain under `project.root`. Output must end in `.lpk`. `project.target_arch` defaults to `amd64` and accepts `amd64` or `arm64`; the target OS remains Linux.
`build.toolchains[].version` is supported only for `go`, `node`, and `rust`; `docker` must omit `version`.

`project.output` is the verified build output and validation Artifact. When the caller sets reusable-workflow input `versioned-release-asset: true`, the workflow copies that verified file to `<package-id>-v<version>.lpk` for the GitHub Release. The copy stays beside the verified LPK under `project.root`. Private publication uses the verified Release Asset URL and SHA256; official publication uploads the same locally verified LPK bytes and SHA256 without receiving that URL.

## Release publication repository

Release routing belongs to reusable-workflow inputs, not the application's `release.github_repository` setting:

| Parameter | Default | Contract |
|---|---|---|
| `with.release-repository` | Current source repository | `owner/repo` receiving Releases, LPKs, and new Release tags; asset lookup/reuse/recovery/download use the same repository. |
| `with.release-target-commitish` | Source build/update commit in the same repository; target default branch in another repository | Optional branch, tag, or SHA belonging to the destination; resolved before building. Existing tags are preserved. Reusable workflow only. |
| Secret `GH_RELEASE_TOKEN` | Current `github.token` | Required for cross-repository non-PR, non-dry runs. Fine-grained PAT or GitHub App token with Contents: write on the target. Independent of source metadata/upstream-note `GH_REPO_TOKEN`. |

Create and initialize the destination with a README commit. For private source A and target B/C, store `GH_RELEASE_TOKEN` in A (or an organization Secret authorized for A), set the token's resource owner to B and selected repository to C, and complete any required organization approval/SSO. The destination should be public for anonymous user/store downloads. Source checkout, updates, PRs, and license/version sync stay in A; no source Git objects are copied to C. Keep `update.strategy: publish`; use `version_source.type: git` for source/tag builds. `versioned-release-asset: true` enables exact versioned-asset reconciliation. Missing credentials and inaccessible/empty destinations fail before building; PR validation and dry runs skip destination preflight API access; optional read-only note lookup may still run and fall back without a destination credential.

The composite Action accepts `release-repository` plus `env.GH_RELEASE_TOKEN` only to reuse existing final notes. Its caller must configure the actual uploader's repository, token, and destination commit. `GH_RELEASE_TOKEN` is filtered out of buildscript and Docker environments. See [the complete cross-repository setup](workflows.md#private-source-with-a-separate-release-repository), including the caller YAML and required GitHub settings.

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

When the actual publication tag has a same-version Release in the selected publication repository (`release-repository`, otherwise the current GitHub Actions repository) containing the expected application LPK (`<package-id>-v<version>.lpk` or the configured legacy output filename), its body is treated as final text and reused without another template pass. For a separate publication repository, the exact actual tag is checked with `GH_RELEASE_TOKEN` (otherwise `GITHUB_TOKEN`) before upstream lookup; a Release event in A is final only when A is also the publication repository. This prevents duplicate headings during store reconciliation. A manually authored Release without that LPK still supplies raw template data. Explicit `changelog` and per-run `changelog-template` inputs override final-body reuse; set `use_github_release_notes: false` to always use the configured template. Resolved notes, explicit changelogs, and template source are limited to 64 KiB of UTF-8 text so they can be forwarded safely as Action inputs. Oversized automatic Release bodies use the template fallback. Leading indentation and trailing newlines are preserved.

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

Stores receive plain text by default: headings and emphasis lose their markup, lists keep their items, links become `label (URL)`, and GitHub alerts such as `[!IMPORTANT]` become `IMPORTANT:`. Code keeps its contents without fences; HTML tags and script/style contents are omitted. Conversion runs at submission for automatic notes, templates, explicit `changelog`, and reconciliation. GitHub Releases and the shared output retain source Markdown so retries never flatten it twice. Set `release.store_changelog_format: markdown` to preserve store Markdown. Both source and converted text are limited to 64 KiB; whitespace-only converted text falls back to `Release <version>`.

## Go Template Manifest handling

Manifests may contain standalone Go Template controls `if`, `else`, `end`, `with`, and `range`. Detect them before YAML parsing, never evaluate repository templates, protect each control line during inspection/editing, and restore its exact bytes, indentation, order, and trim markers. Inline expressions remain unchanged. Fail closed on marker collisions, missing/duplicate markers, invalid protected YAML, ambiguous image targets, or changed control lines; do not replace template values with guessed deployment data.

## Version source

- `type: image`: Docker automation; `image` must name one configured image ID.
- `type: git`: tag/release/static/Exec/source builds; `image` must be empty.

The version source answers “which upstream version changes package.yml.” The image target answers “which Manifest field changes.” They are separate decisions.

## Channels

| Channel | Required behavior |
|---|---|
| `stable` | Highest non-prerelease SemVer by default; sort may be `semver` or Docker Hub `updated` |
| `beta` | Highest alpha/beta/rc/preview SemVer by default; sort may be `semver` or Docker Hub `updated` |
| `date` | Date-like tags mapped to stable SemVer; sort may be `semver` or Docker Hub `updated` |
| `nightly` | `tag_regex` required; newest target-image creation time; sort is `created` |
| `custom` | `tag_regex` and explicit `semver`, `created`, or Docker Hub `updated` sort required |

Use `exclude_regex` to remove Windows/ARM tags. `version_regex` must contain `(?P<version>...)`; `version_template` defaults to `{version}`. Every named capture is available as an exact placeholder. For example, `^(?P<version>\d{8})\.0*(?P<build>[1-9]\d*)$` plus `{version}.{build}.0` maps `20260603.01` to `20260603.1.0`. Unknown placeholders and non-SemVer expanded values fail closed.

Use `channel: date` for fixed-width date tags that are mapped by a regex/template, for example:

```yaml
channel: date
tag_regex: '^[0-9]{8}$'
version_regex: '^(?P<version>[0-9]{4})(?P<month>[0-9]{2})(?P<day>[0-9]{2})$'
version_template: '{version}.{month}.{day}'
```

Date uses stable-channel ordering. After any regex/template mapping, the three
numeric SemVer core components are canonicalized so padded fields are valid:
`20260626` becomes `2026.6.26` and `20260101` becomes `2026.1.1`. Explicit
zero-stripping expressions such as `0*(?P<build>[1-9]\d*)` remain compatible;
prerelease and build identifiers continue to use strict SemVer validation.

Design `tag_regex` to filter a release family rather than the currently selected immutable version. First inspect representative upstream tags, then keep the four decisions separate:

1. `channel` defines stable, prerelease, date, nightly, or custom semantics.
2. `tag_regex` includes candidates that may appear in future runs.
3. `version_regex` plus `version_template` extracts and normalizes package SemVer when tag text is nonstandard.
4. `sort` chooses the winning candidate.

For example, to remain on the v2 release line, use `channel: stable`, `sort: semver`, and `tag_regex: '^v?2\.\d+\.\d+$'`. Do not use `tag_regex: '^2\.2\.0$'` after observing version 2.2.0: that immutable exact match excludes every future patch and minor release and is not an automatic update strategy. If the user explicitly wants an immutable one-version pin, state that future discovery is disabled. Exact filters such as `^latest$` are appropriate only for mutable channel names paired with digest comparison, or for that explicit no-update pin.

### Mixed immutable tag families

Some repositories publish several incompatible release families together. The Jenkins image, for example, combines plain two-part weekly tags such as `2.578`, three-part LTS tags such as `2.568.2`, runtime variants such as `2.578-jdk21`, and aliases such as `latest`. If the application intentionally follows the weekly family, default stable discovery can select the LTS family instead. `sort: updated` is also the wrong repair: these are immutable releases whose winner is defined by mapped SemVer, not Docker Hub `last_updated` metadata.

Filter the intended family before mapping and sorting:

```yaml
images:
  - id: ci-server
    target: service
    service: ci-server
    source: jenkins/jenkins
    channel: custom
    sort: semver
    tag_regex: '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
    version_regex: '^(?P<version>(0|[1-9][0-9]*)\.(0|[1-9][0-9]*))$'
    version_template: '{version}.0'
    delivery:
      mode: mirror
```

This admits current and future plain weekly tags, rejects LTS/JDK/alias tags, and maps `2.578` to strict package SemVer `2.578.0`. Keep `update.allow_downgrade: false`; a `VERSION_DOWNGRADE_BLOCKED` result after selecting the wrong family is evidence to repair filtering and mapping, not permission to enable rollback. See [`lazycat-contrib/jenkins-lzcapp`](https://github.com/lazycat-contrib/jenkins-lzcapp) for the maintained real-repository configuration.

Nightly mutable tags become deterministic SemVer values based on creation time and the configured target-platform digest.

For a registry that exposes only a mutable tag such as `latest`, configure the image version source with `bump: patch`, plus `channel: custom`, `sort: created`, and an exact `tag_regex`. The Action compares the selected target-platform digest with the currently delivered digest. Equality preserves the current package version; a change increments only the stable SemVer patch component. Bump mode rejects prerelease/build package versions, `allow_downgrade: true`, `version_regex`, non-created rules, and unverified mirrors. Mutable direct/mirror references are digest-pinned; mutable mirrors require `require_digest_match: true`. Official publication still requires LazyCat delivery.

Mutable LazyCat delivery stores the selected source digest in the Manifest upstream comment and uses that baseline instead of anonymously inspecting the private LazyCat Registry. A legacy LazyCat runtime without a baseline performs one authenticated copy and compares the returned content-addressed reference; an external runtime performs one migration copy without bumping. Dry-run fails closed only when a legacy private runtime has no persisted baseline.

Registry discovery uses complete `github.com/google/go-containerregistry` pagination. Omit `max_tags` and `max_matching_tags`, or set both to `0`, for automatic discovery even when upstream has more than 10000 or 50000 valid tags. Pages are filtered immediately and matching names are deduplicated; the complete result is ranked before inspecting any manifest. Safeguards are a 10-minute overall discovery deadline, a 32 MiB retained-state accounting budget shared by names and pagination cursors, and a default 4 MiB tag-page body limit. The accounting budget is not a total process-memory limit. A resource, timeout, or pagination failure must not yield partial candidates.

Positive per-image caps remain optional and cannot exceed `50000`; when both are positive, `max_matching_tags` must not exceed `max_tags`. The raw cap counts all returned records, including duplicates; the matching cap counts unique regex/exclude matches. Existing explicit limits are not silently removed. To migrate a previous manually raised-count workaround, omit both limits or set both to `0`. Do not truncate first/top N names, depend on lexicographic order, or pin one immutable version to hide discovery errors. SemVer retains full ranking and platform fallback. GHCR's standard tag API has no timestamps. Docker Hub `sort: updated` uses `last_updated`, then mapped SemVer and tag name; follow metadata `next` independently of total Count or short pages, and fail closed if requested timestamps are missing. Never replace tag update time with OCI creation time. `created` rules still inspect every eligible target manifest.

## Image target examples

Service:

```yaml
images:
  - id: web
    target: service
    service: web
    source: ghcr.io/acme/web
    channel: stable
    delivery:
      mode: lazycat
```

Application image:

```yaml
images:
  - id: runtime
    target: application
    source: ghcr.io/acme/runtime
    channel: beta
    delivery:
      mode: direct
```

Mirror:

```yaml
delivery:
  mode: mirror
  require_digest_match: true
```

`image_template` is optional. Docker Hub defaults to `docker.1ms.run/<repository>:{tag}` and GHCR defaults to `ghcr.1ms.run/<repository>:{tag}`. A historical explicit template is preserved when no environment override is set. `LAZYCAT_DOCKER_MIRROR` and `LAZYCAT_GHCR_MIRROR` replace the corresponding prefix; `LAZYCAT_REGISTRY_MIRRORS` adds comma-separated `registry=mirror-prefix` mappings for arbitrary registries. The reusable workflow obtains these values from explicit inputs and then same-named GitHub Variables; missing values are empty and trigger fallback. Prefixes may include a path but not a URL scheme, tag, or digest.

Resolution precedence is runtime environment mapping, historical `image_template`, then the built-in Docker Hub/GHCR default. New configurations keep `source` explicit. During migration only, mirror delivery may recover a missing source from the Manifest `upstream` comment or a recognized built-in/configured mirror reference. It never writes that recovered source back to `.github/lazycat-action.yml` and fails before Registry access when recovery is ambiguous.

For mutable version sources using `bump: patch`, `migrate_on_mirror_change: false` is the default: equal digests retain the existing runtime reference even when the configured accelerator changes. Keep that behavior unless the user explicitly requests address-only migration. To opt in per image under `images[].delivery`:

```yaml
delivery:
  mode: mirror
  require_digest_match: true
  migrate_on_mirror_change: true
```

This option is valid only for mirror delivery and requires `require_digest_match: true`. When the effective mirror registry or repository path changes, the next image check uses the current digest-pinned runtime as its baseline and verifies only the new mirror's target platform and source digest; the old mirror may be offline. Verification failures or a missing digest pin stop before Manifest edits. An address-only migration retains the application version; dry-run reports the change without writing files. The Action does not rewrite its configuration or replace existing Release assets/store versions. Publishing an updated LPK to installed applications needs a new application version. Ordinary versioned-tag updates retain their existing behavior.

Mirror verification is a read-only Registry operation and reports `MIRROR_VERIFICATION_FAILED`; it does not use the LazyCat image-copy path.

## Build environment

Buildscripts receive version, tag, channel, source date, and LazyCat target variables derived from `project.target_arch`. They do not receive LazyCat credentials, private-store credentials, Registry credentials, GitHub tokens, or GitHub control-file paths.

Only local Docker/buildscript work requires Docker. OCI inspection, direct/mirror edits, and LazyCat remote Registry copying do not invoke local Docker.

## Version downgrade guard

```yaml
update:
  strategy: publish
  allow_downgrade: false
  version_source:
    type: image
    image: web
```

`allow_downgrade` defaults to false. The mapped version-source image SemVer must be greater than or equal to the current package version before delivery or file writes. Equal versions may refresh an image reference or digest. Set true only after the user explicitly confirms an intentional rollback; otherwise `VERSION_DOWNGRADE_BLOCKED` is the required fail-closed result.

## Official store

```yaml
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

Defaults: locales `zh,en`; language `zh`; application name from `package.yml.name`. Application metadata is valid only with `create_if_missing: true`.

The additional information and screenshot fields are optional. Automatic information submission is enabled when any of `brief`, `description`, `keywords`, `support_pc: true`, `support_mobile: true`, `screenshot_pc_files`, or `screenshot_mobile_files` is present. `language`, `name`, `source`, and `source_author` alone retain create-only behavior. Both support flags default to false. When enabled, authenticated state detection uses `/api/v3/developer/app/list` with an exact package match; the public catalog is not a first-submission signal. The Action distinguishes:

| State | Behavior |
|---|---|
| Application missing | Create it when `create_if_missing: true`, then submit LPK and information together. |
| Application exists, information incomplete | Upload configured screenshots and submit one information review with the LPK. |
| Information already approved | Submit only the new LPK/version; do not upload or replace screenshots. |
| Review already pending | Stop with `CONFLICT` before uploading the LPK or screenshots. |

`brief` is required when automatic information submission is enabled. At least one of `support_pc` or `support_mobile` must be true. PC support requires 2-8 `screenshot_pc_files`; mobile support requires 3-8 `screenshot_mobile_files`. A screenshot list is invalid when its matching support flag is false.

Screenshot paths are relative to `project.root` and must name committed local PNG/JPEG regular files. Remote URLs are unsupported. Inputs are limited to 15 MiB and 320-3840 pixels in both dimensions, then center-cropped to 16:9 and encoded as PNG. Parent traversal, absolute paths, symbolic links, unsupported formats, and unsafe filenames fail closed. Safe Action diagnostics may expose only the repository-relative screenshot path and an allowlisted reason.

For agent-generated screenshots, use `agent-browser` to open the application at project-confirmed PC/mobile viewports and states, capture files such as `.github/screenshots/pc-1.png` and `.github/screenshots/mobile-1.png`, verify the minimum counts, then commit and push them to a ref the reusable workflow will checkout. The Action reads the checkout; an uncommitted or unpushed file on the agent's machine is unavailable to GitHub Actions.

`continue_if_newer_version` defaults to true. In an automatic scheduled or manually dispatched direct-publication run, a pending official review is compared with the selected version-source image candidate before mirror verification, LazyCat delivery, or file edits. Mutable `bump: patch` candidates use the persisted source digest to select the current version for an unchanged digest or the next patch for a changed digest; a missing trusted baseline fails closed, and LazyCat delivery copies the selected source through that digest-pinned reference. An equal or newer review pauses the run; an older review allows the same selected candidate to continue through publication. The reusable workflow performs a second authenticated comparison against the final verified LPK immediately before official upload. Set false to pause for every pending review without selecting an image and at final publication. Plain Git sources pause for any pending review. For `type: git` with a pinned `embedded_image`, explicitly set `stores.official.continue_if_newer_version: true` to compare the discovered stable image version before editing files and the verified LPK again before official upload. Only a strictly newer version continues. Omitted or false keeps the conservative Git behavior. Invalid/non-SemVer comparisons and review lookup/authentication failures fail closed. Explicit operations, dry runs, `pull` strategy, and Tag/Release publication do not use this gate.

`skip_if_version_exists` defaults to false. When true, the Action anonymously queries the exact package after LPK verification. Equality skips with `skipReason: version-already-online`. When both values are valid SemVer, a newer online version skips with `skipReason: online-version-newer` while `allow_downgrade: false`; explicit `allow_downgrade: true` permits publishing. A non-SemVer value uses exact equality only. All skips happen before resolving official credentials. Anonymous lookups make up to three attempts with exponential backoff for status-less connection failures, HTTP 429, and HTTP 5xx. Not-found continues; other errors or retry exhaustion fail closed. `dry-run` does not query.

LPK upload timeout starts at 30 seconds and doubles on each retry, capped by `stores.official.retry.max_upload_timeout` (default `600s`, minimum `30s`). The default three attempts allow 30, 60, and 120 seconds; additional attempts allow 240, 480, then 600 seconds. A custom cap such as `90s` gives 30, 60, 90, 90 seconds. This timeout is separate from the backoff wait (`initial_delay`/`max_delay`). Application checks and review submission retain their existing timeouts; caller cancellation/deadlines still stop the upload.

`retry.enabled` defaults to true, with three total attempts (the initial request plus up to two retries), exponential backoff with full jitter, `initial_delay: 2s`, and `max_delay: 30s`. Set `enabled: false` to disable retries, or set only `max_attempts` to customize the attempt limit. When enabled, `max_attempts` is 2-10 and includes the first attempt; `initial_delay` and `max_delay` use Go duration syntax. Upload/check failures may retry status-less connection/TLS/reset failures, HTTP 429, and HTTP 5xx. Review creation retries only HTTP 429; a review network failure or 5xx is returned without replay because the request may already have succeeded. Do not retry cancellation, deadline expiry, authentication/permission errors, NotFound, integrity failures, HTTP 400, or another 4xx. A retry before review rechecks application existence and reopens the LPK, while credentials resolve once. Valid `Retry-After` values can extend the jittered delay up to `max_delay`.

Official lint does not turn every compatibility warning into a failure. Unknown `container_name` remains a visible warning; only official warnings block the official precheck, and an equal/newer online version skips before that precheck. Official HTTP failures keep the safe stage and status. The raw body is hidden, while a recognized JSON `message`, `msg`, string `error`, or nested `error.message`/`error.msg` may be displayed after one-line normalization, a 512-byte limit, and credential suppression.

LazyCat developer-platform writes use a PAT in `LZC_API_TOKEN` by default. New and generated callers must not map `LAZYCAT_TOKEN`. Retain `LAZYCAT_TOKEN` only for an existing caller that still depends on an lzc-cli session token and has not migrated to PAT authentication; that path preserves the legacy developer endpoints and `X-User-Token` authentication. These variables are not aliases, and both should not be mapped as a speculative fallback. The reusable workflow accepts them separately for backward compatibility without creating, copying, or synchronizing GitHub Secrets. PAT production defaults are `LZC_API_HOST=appstore.api.lazycat.cloud` and `LZC_APPSTORE_COS_DOMAIN=dl.lazycat.cloud`; either domain may be overridden through its environment variable. Override values contain no scheme or path. Username/password login, `LZC_CLI_TOKEN`, and token files remain unsupported.

## MiaoMiao private store

```yaml
stores:
  private:
    enabled: true
    skip_if_version_exists: true
    name: Example App
    summary: Published from CI
```

Secrets: `APPSTORE_URL`, `APPSTORE_TOKEN`, optional `APP_ID`, and optional comma-separated `PRIVATE_STORE_GROUP_CODES`. Group codes never belong in this YAML. They are used only for anonymous exact-package lookup and the toolkit sends them through `X-Group-Codes` with Cookie and redirect isolation.

`skip_if_version_exists` has the same default-off, `version-already-online`, `online-version-newer`, non-SemVer fallback, bounded transient-lookup retry, not-found, fail-closed, and network-free dry-run behavior as the official option. `allow_downgrade: false` protects each store independently. Without `APP_ID`, the write client searches by exact package ID and creates a separate application if missing. Since v1.3.9, `stores.private.resolve_by_name` defaults to false so independent same-name packages cannot select each other's entry. Set it to true only for an intentional historical package migration: this enables authenticated `GET /api/v1/apps/by-name?name=...` using `stores.private.name`, permits a different historical package ID, and appends external versions by the returned ID. A 404 creates an application; every other resolver error stops. Explicit `APP_ID` always requires a matching package ID. Requests always send `sourceType: GITHUB`, the GitHub Release Asset `downloadUrl`, and locally computed `sha256`.

With scheduled or manually dispatched `publish` automation, an unchanged image check recovery-builds the current version when its Release or exact versioned asset is missing. An existing exact `<package-id>-v<version>.lpk` can repair a missing store submission without rebuilding. The workflow verifies the GitHub asset digest and downloaded bytes before either store call; it never substitutes an unversioned or differently named LPK.

Secret scope is a workflow concern, not a configuration field. An organization Secret must authorize the repository. If the same name is defined more than once, Environment overrides Repository and Repository overrides Organization.

## GitHub license synchronization

`update.sync_license` is an optional boolean that defaults to `true`; set `false` to opt out. `check` and `build` inspect `package.yml.homepage`. For GitHub repository URLs, the Action queries `GET /repos/{owner}/{repo}/license` with a 10-second limit. A valid API SPDX identifier takes precedence; missing/`NOASSERTION` identifiers trigger `github.com/google/licensecheck` on the base64 LICENSE content. Accept only one distinct text match with at least 90% coverage. Missing licenses, uncertain or multiple matches, failed queries, and failed edits leave the existing license intact and do not block subsequent work. Non-GitHub homepages, dry runs, existing-LPK publish operations, and initial official-review pauses do not perform this check.

`license-changed`, `license`, and `license-file` expose whether synchronization occurred, the detected identifier, and a license-only package snapshot before version edits. `changed` also includes license changes. The workflow token is supplied by the composite Action; anonymous public-repository lookup is supported. A license-only change does not increment the application version.

## Local Docker image builds

`lzc-build.yml.images` builds local OCI images; the Action config's `images` list manages registry updates. Do not interchange them. A local entry supports `dockerfile`, `dockerfile-content`, `context`, and `builder: local` (default); `alias: path/to/Dockerfile` is also supported. Exactly one Dockerfile form is required. Context defaults to the file Dockerfile's directory, or the project root for inline content. Paths must stay under `project.root`; file Dockerfiles must be inside their context. `builder: remote`, explicit `upstream-match` deduplication, and unknown fields are unsupported.

Every Manifest `embed:<alias>` must have a matching local entry. Images are exported for `project.target_arch`, fully embedded with an empty upstream in `images.lock`, and checked for platform, blob digest, rootfs diff ID, and complete tar/gzip content. Use Git/package versions and LPK v2 `min_os_version: 1.5.0` or higher. A registry image version source cannot point at an embedded target. No application-image push or daemon base-image pre-pull is required; BuildKit still fetches Dockerfile base images normally.

## Repository Website synchronization

`update.sync_homepage` is an optional boolean, enabled by default. A successful `check`/`build` fills the current GitHub.com repository's empty Website from the valid HTTP(S) `package.yml.homepage`, without replacing an existing value or modifying the upstream repository. Set `sync_homepage: false` to opt out. This does not change package files or their `changed` result. Local/non-GitHub runs, GitHub Enterprise hosts, dry runs, PR events, failures, official-review pauses, and direct publication of an existing LPK skip it. API/permission failures warn and continue, with a combined 10-second timeout. The environment's `GITHUB_REPOSITORY` identifies the target.

Optional `GH_REPO_TOKEN` takes precedence over `GITHUB_TOKEN` and requires repository Administration: write permission for fine-grained PATs. Ordinary workflow tokens usually cannot update repository settings. The credential is excluded from buildscript and Docker environments.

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
