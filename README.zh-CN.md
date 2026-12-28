# LazyCat GitHub Action

[English](README.md)

`ca-x/lazycat-github-action` 用于检查 Docker 镜像版本、精确更新 LazyCat Manifest、构建 LPK、创建更新 Pull Request，并把校验后的 LPK 上传到 GitHub Release。

Action 使用 [`github.com/lib-x/lzc-toolkit-go`](https://github.com/lib-x/lzc-toolkit-go) `v0.6.0`，兼容基线是 `@lazycatcloud/lzc-cli` `2.0.9`。

## 按项目选择起点

| 想做什么 | 参考示例 |
| --- | --- |
| 打包静态网站或 Exec 应用 | [静态网站](examples/typescript-static) · [Go](examples/go-exec) · [Rust](examples/rust-exec) · [TypeScript Exec](examples/typescript-exec) |
| 跟踪 Docker 镜像 | [稳定版](examples/docker-stable-lazycat) · [镜像加速](examples/docker-mirror) · [内嵌镜像](examples/docker-embed) |
| 自动交付 | [Pull Request 和 Release](#pull-request-和-release-工作流) · [商店发布](examples/stores) |

### 先在本地预览

从 [v1.5.5 正式版](https://github.com/ca-x/lazycat-github-action/releases/tag/v1.5.5) 下载并解压对应架构的 Linux 包，将 `cli` 设为可执行文件的绝对路径。也可以用 Go 1.25+ 从源码构建：

```bash
# 在本仓库根目录执行
cli="$(mktemp -d)/lazycat-action"
go build -o "$cli" ./cmd/lazycat-action
export LAZYCAT_LANGUAGE=zh-CN

# 切换到你的应用根目录，或用仓库自带的静态项目试跑：
cd testdata/static-app
"$cli" doctor
"$cli" plan
```

`doctor` 离线检查配置、项目文件、版本和已声明工具是否可用。`plan` 模拟手动触发 `auto`，可能查询 Registry 或 GitHub，但不修改项目、不复制镜像、不构建、不提交商店。也可单次指定 `--lang zh-CN` 切换摘要和排错建议。遇到报错可用 `"$cli" explain BUILD_FAILED` 查询处理方法。

**还没有 Action 配置？** 无镜像的静态或 Exec 项目可运行 `"$cli" doctor --config :source` 和 `"$cli" plan --config :source`。默认使用 Git 版本源、`pull`、`linux/amd64` 和 `dist/application.lpk`，关闭许可、主页同步和 Release 清理。`"$cli" init` 可将这些默认值写入 `.github/lazycat-action.yml`，不会覆盖已有文件。配置缺失时不会自动启用默认值。含服务、Docker 镜像、自定义路径或发布策略时，请参考上表显式配置。

**准备打包？** `"$cli" build` 构建并校验当前项目，**不会应用镜像预览中的更新**。它可能执行项目脚本，请只在可信仓库中运行。它不创建 GitHub Release，也不提交商店。可用 `--config PATH` 指定配置文件，或用 `--config :source` 跳过初始化。

### 在 GitHub 上预览

从 `v1.5.0` 起，`@v1` 支持 `:source`、`language` 和分阶段构建。已配置的项目可手动预览，无需传入商店密钥：

```yaml
on: workflow_dispatch
jobs:
  preview:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      dry-run: true
      keep-alive: false
      # config: ':source'   # 仅限不含镜像的静态或 Exec 项目
      language: zh-CN
```

在步骤摘要查看结果、版本、目标平台和下一步。只预览请使用 `dry-run`：单独设置 `pull` 仍可能在 Tag 或默认分支推送时创建 Release。**关闭预览后**，工作流可能先更新文件和交付镜像，再安装工具链。只有需要构建或补齐 Release 资产时，才安装指定的 Go、Node、Rust 或 Docker 工具。恢复构建前会校验已保存的选版结果和打包元数据。直接使用 Composite Action 时仍由调用方准备工具链。

## 选择使用方式

两个公开入口都受支持，并共同跟随浮动的 `v1` 发布标签：

| 入口 | 引用方式 | 适用场景 |
|---|---|---|
| Composite Action | `ca-x/lazycat-github-action@v1` | 现有 job 已经负责 checkout、权限、工具链安装和 GitHub 写操作。 |
| Reusable Workflow | `ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1` | 需要完整 LazyCat CI/CD，包括工具链、Pull Request、Artifact、tag、Release、Asset 和商店发布。 |

为什么 reusable workflow 的写法比 `KSXGitHub/github-actions-deploy-aur@v4.2.0` 这类 Action 长？因为 GitHub 对两种入口规定了不同语法。仓库根目录的 `action.yml` 属于 step 级 Action，使用较短的 `<owner>/<repo>@<ref>`；reusable workflow 属于 job 级工作流文件，必须写成 `<owner>/<repo>/.github/workflows/<file>@<ref>`。路径较长不代表需要安装另一个仓库，只是明确选择“完整自动化工作流”，而不是单个 composite step。

当前官方 checkout 和 Node setup Action 使用 Node.js 24 运行时；self-hosted GitHub Actions Runner 必须为 `v2.327.1` 或更高版本。由调用方管理的 composite job 应使用 `actions/checkout@v7` 和 `actions/setup-node@v7`；reusable workflow 内部的 setup-go、github-script、Docker setup/login、Pull Request 创建和构建证明 Action 也使用当前受支持的主版本。

一般 CI/CD 推荐调用 reusable workflow：

```yaml
jobs:
  lazycat:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      config: .github/lazycat-action.yml
    secrets: inherit
```

也可以在现有 job 中直接调用 composite Action：

```yaml
- uses: ca-x/lazycat-github-action@v1
  id: lazycat
  with:
    operation: build
    version: ${{ github.ref_name }}
```

Gitea Actions 和 Forgejo Actions 用户应通过完整 URL 直接调用 composite Action，GitHub reusable workflow 不能原样迁移。具体配置和限制见[《在 Gitea Actions 和 Forgejo Actions 中使用 LazyCat GitHub Action》](docs/gitea-forgejo-actions.zh-CN.md)。

调用方不需要编译本项目。启动脚本会按 Runner 架构下载 Action 二进制，并校验发布包 SHA256。

## 防止定时任务因仓库不活跃被停用

Reusable workflow 默认开启 `keep-alive: true`。首次符合条件的运行会在调用仓库默认分支创建 `.github/lazycat-keep-alive.txt`，记录 UTC 时间、运行 ID 和重试序号。此后距离上次记录满 45 天才再次提交。时间戳缺失、无效或晚于当前时间时会立即重写。

在调用 job 的 `with:` 中设置 `keep-alive-interval-days`（非负整数，默认 45；0 表示每次符合条件都提交）。[GitHub 可能在公开仓库连续 60 天无活动后停用定时任务](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule)，默认间隔预留了 15 天的调度时间。

该步骤在定时运行、默认分支 push 或手动运行、tag push 和 Release 运行末尾执行。PR、dry-run 和取消的运行会跳过。调用仓库的 `GITHUB_TOKEN` 需要 `contents: write`，且默认分支规则须允许它提交。权限或分支规则阻止写入时会记录警告。该 token 创建的提交不会触发 push workflow。

在调用 job 的 `with:` 中设置 `keep-alive: false` 即可关闭。已停用的定时任务需要在 GitHub Actions 页面或用 `gh workflow enable` 重新启用。直接使用 composite Action 的 job 自行管理 GitHub 提交。

## 私有源码与 LPK 分仓发布

工作流在源码仓库 A 运行，通过 `with.release-repository: B/C` 把 LPK 发布到 B 组织的 C 仓库。构建、源码更新提交/PR、license 和版本同步仍在 A；Release、为 Release 新建的 tag、LPK 上传、已有资产复用和商店补发下载均使用 B/C。不会向 C 推送或复制 A 的源码 Git 对象；GitHub 自动生成的 Source code 压缩包只包含 C 自己的文件。

需要配置以下项目：

1. **创建并初始化 B/C**：至少提交一个 README。若用户或商店需要免登录下载 LPK，应将 C 设为公开仓库；C 无需再配置发布工作流。
2. **创建发布 token**：推荐 fine-grained PAT，`Resource owner` 选 B，`Only select repositories` 选 C，`Repository permissions → Contents` 设为 **Read and write**。token 所属用户须有 C 的写权限；若组织要求审批或 SSO 授权，需要完成这些步骤。也可使用对 C 有同等权限的 GitHub App installation token。
3. **在 A 配置 Secret**：进入 **A → Settings → Secrets and variables → Actions**，新增 **`GH_RELEASE_TOKEN`**，填入上述 token。使用组织 Secret 时需授权 A。Secret 应放在运行工作流的 A 中；仅放到 C 中不会被 A 读取。A 自带的 `GITHUB_TOKEN` 无法跨仓库发布。
4. **配置 A 的调用工作流**：现有 `.github/lazycat-action.yml` 使用 `update.strategy: publish`；源码/tag 构建使用 `update.version_source.type: git`。在调用工作流中添加目标仓库和显式 Secret 映射：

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

保留应用已有的 `toolchains` 和版本参数；启用商店时继续按需映射相应 Secrets。在 A 推送应用 tag（例如 `v1.2.3`）即可发布，也可手动运行并使用 `package.yml.version`。

| 参数 | 默认值 | 用途 |
|---|---|---|
| `release-repository` | 当前源码仓库 | 接收 Release 和 LPK 的 `owner/repo`，配置在工作流 `with` 中。 |
| `release-target-commitish` | 同仓库使用源码构建/更新提交；跨仓库使用目标仓库默认分支 | 可选，填写 **C 中的**分支、tag 或 SHA。构建前解析为目标提交，仅用于创建缺失的 Release tag；已有 tag 保持原指向。 |
| `GH_RELEASE_TOKEN` | 同仓库回退到 `github.token` | 跨仓库且非 PR、非 dry-run 时必填；供 Release 操作和已发布说明复用使用，与 `GH_REPO_TOKEN` 分开。不会传入 buildscript 或 Docker 构建环境。 |
| `versioned-release-asset` | `false` | 推荐设为 `true`，使用 `<package-id>-v<version>.lpk` 文件名并支持已有资产的商店补发。 |

目标仓库留空时保持原有同仓库发布行为。PR 验证和 dry-run 不要求目标仓库 token；目标格式/ref 无效、缺少跨仓库 token、目标仓库不可访问或尚无提交时，会在构建前报错。商店补发从 C 下载相同版本的确定资产，同时核对 GitHub 与本地 SHA256。

`release.github_repository` 仍然是**发布说明的上游来源**，不用于设置 LPK 上传仓库。自动探测同版本发布说明默认开启；C 的实际 tag 已有本应用 LPK 时，使用 `GH_RELEASE_TOKEN` 复用其最终说明；普通上游查询仍使用 `GH_REPO_TOKEN` 或 A 的 `GITHUB_TOKEN`。如不想把 A 的私有 Release 正文用于公开说明，可传显式 `changelog`，或设置 `release.use_github_release_notes: false` 并填写 `release.changelog_template`。

直接使用 composite Action 时，`release-repository: B/C` 和 `env.GH_RELEASE_TOKEN` 只提供最终发布说明复用所需的信息；调用方仍需给自己的上传步骤配置 `repository: B/C`、token，以及属于 C 的目标提交。单独执行 composite step 不会创建 GitHub Release 或上传 LPK。

## 自动补全 GitHub 仓库 Website

`update.sync_homepage` 默认开启。`check` 或 `build` 成功后，Action 查询当前运行仓库 About 中的 Website（GitHub API 的 `homepage` 字段）；为空时填入 `package.yml.homepage` 中的有效 HTTP(S) 网址。已有 Website 会保留，不会修改该网址指向的上游仓库。这只更新 GitHub 仓库设置，不修改 package 文件、不创建 commit，也不将受管文件的 `changed` 输出设为 true。

仅在 GitHub.com Actions 中启用，要求 `GITHUB_SERVER_URL=https://github.com` 和有效的 `GITHUB_REPOSITORY`。本地运行、其他托管平台（当前也不支持 GitHub Enterprise 主机）、包网址为空或无效、dry-run、PR 事件、构建/检查失败、官方审核暂停和直接发布已有 LPK 到商店时均跳过。API 请求失败或权限不足只记录提示，后续任务继续执行；查询和更新共用 10 秒超时。

更新当前源码仓库的设置需要仓库管理权限，普通 workflow `GITHUB_TOKEN` 通常无法执行，即使已设置 `contents: write`。可配置可选 Secret `GH_REPO_TOKEN`，使用对目标仓库拥有 **Administration: write** 权限的 fine-grained PAT；classic PAT 需要相应仓库访问权限。Action 优先使用 `GH_REPO_TOKEN`，缺省时回退到 `GITHUB_TOKEN`。调用 reusable workflow 时显式传入：

```yaml
secrets:
  GH_REPO_TOKEN: ${{ secrets.GH_REPO_TOKEN }}
```

调用 composite Action 时通过 `env.GH_REPO_TOKEN` 传入。该凭据不会传入项目 buildscript 和 Docker 构建进程。关闭方式：

```yaml
update:
  sync_homepage: false
```

## GitHub license 自动同步

默认启用 `update.sync_license: true`。在 `check` 或 `build` 时，如果 `package.yml.homepage` 指向 GitHub 仓库，Action 查询 `GET /repos/{owner}/{repo}/license`，优先使用有效的 `license.spdx_id`。API 未识别（例如 `NOASSERTION`）时，使用 `github.com/google/licensecheck` 解析 API 返回的 LICENSE 原文；仅接受覆盖率至少 90% 且识别出一种 license 的结果，不推断多 license 的 AND/OR 关系。

识别结果与 `package.yml.license` 不一致时更新该字段。reusable workflow 将 license 更新单独提交为 `chore: sync upstream license to <license> [skip ci]`，与镜像、版本更新分开；仅 license 变化也能创建 PR 或直接提交，不会因此递增版本或重建已有 Release。Tag/Release 成功发布后的默认分支同步也将 license 与版本分开提交。composite Action 仅更新文件并输出 `license-changed`、`license`、`license-file`（版本更新前的 package 快照），由调用方完成独立提交。

查询超时、限流、网络错误、仓库没有 LICENSE、解析不确定或无法保存 license 更新时，保留原值，记录提示并继续后续构建和发布。查询最长 10 秒；`dry-run`、直接商店发布已有 LPK、官方审核初始暂停均不查询或修改 license。Action 默认使用 GitHub workflow token 查询；公开仓库也支持匿名查询。

关闭方式：

```yaml
update:
  sync_license: false
```

## 从源码构建 Docker 镜像并内嵌到 LPK

没有发布容器镜像的应用，可以直接从源码构建镜像并装进 LPK v2，无需推送应用镜像到 registry。在 `lzc-build.yml` 定义构建，在 `lzc-manifest.yml` 引用同名 alias：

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

Action 配置使用 Git/package 版本来源，并选择 Docker 工具链：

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

调用 reusable workflow 时也设置 `toolchains: docker`。构建前需准备好源码目录；例如通过项目 buildscript 拉取源码时，设置 `run_buildscript: true`。Git 版本项目的 `auto` 在 Tag、Release、手动和定时事件下都会走构建，不会自动发现上游源码版本或递增包版本。不要将本地构建 alias 放入 Action 配置顶层的 `images` 列表，该列表用于 registry 镜像更新。混合镜像检查会跳过 `embed:` 目标，继续检查普通镜像；内嵌目标不能用作镜像版本来源。

Runner 需要 Docker、Buildx 和支持 OCI 导出的 builder，推荐 `docker-container` driver。直接调用 composite Action 时，应先通过 `docker/setup-buildx-action@v4` 等方式配置 Buildx。构建遵循 `project.target_arch`，默认 `amd64`，也支持 `arm64`；跨架构 Dockerfile 中的 `RUN` 需要 QEMU 或合适的原生 builder。reusable workflow 在选择 Docker 后配置 Buildx 和可选 QEMU。基础镜像由 BuildKit 正常获取，不需要单独预拉取到 Docker daemon，也不需要推送应用镜像。

Action 直接导出完整 OCI 镜像，将全部 layer 内嵌，`images.lock` 的 upstream 留空。打包前校验目标架构、blob digest、rootfs diff ID 及每层完整的 tar/gzip 内容，不调用 CLI 的 Docker-save/local-pack 实现。支持 `app: path/to/Dockerfile` 简写、`dockerfile-content: |` 和可选 `context`。context 默认是 Dockerfile 所在目录；内联 Dockerfile 默认使用项目根目录。Dockerfile/context 必须位于 `project.root` 内，文件形式的 Dockerfile 还必须在 context 内。`builder` 默认 `local`；显式远程 builder、`upstream-match` layer 去重和未知构建字段会被拒绝。

内嵌 LPK 沿用已有 GitHub Release、SHA256 校验和私有商店发布流程。官方发布仍需显式配置，并遵守已有 lint/审核检查。LPK v2 需要 `package.yml.min_os_version: 1.5.0` 或更高版本。[完整示例](examples/docker-embed) 默认仅发布 GitHub Release，两个商店均关闭；需要社区发布时启用私有商店并配置 Secrets。

### 跟随上游镜像并保留离线安装

若只是将现成镜像原样内嵌，在上例 `type: git` 同级增加 `embedded_image: app`。别名须对应 `embed:app` 和 `lzc-build.yml.images.app`。已跟踪的本地 Dockerfile 只能有一行 `FROM registry.example.org/team/app:1.2.3@sha256:<64 位小写十六进制>`，初始版本须与 `package.yml` 相同，摘要使用目标平台的镜像摘要。须使用 `publish`、Docker、`run_buildscript: false` 且禁止降级。不要用于源码构建或基础镜像。

在分支上通过 `schedule` 或 `workflow_dispatch` 运行 `operation: auto`，不指定版本。Action 选取目标平台最高的稳定 `X.Y.Z` 标签，构建完整内嵌 LPK 后，复用工作流一起提交包版本和 Dockerfile。可用 `dry-run: true` 预览。无更新时复用已有 Release 附件进行商店补偿。显式构建、Tag、Release 只校验指定版本；版本不一致、同版本摘要变化或降级时停止。`release.github_repository` 仅提供发行说明，不用于发现版本。

## 部署参数校验

Action 默认校验 `lzc-deploy-params.yml`，或 `lzc-build.yml` 中 `deploy_params` 指定的文件。部署参数应放在这个独立文件中。支持的参数类型只有 `bool`、`lzc_uid`、`string` 和 `secret`；`enum`、`options` 等未定义类型或字段会直接阻断运行。

校验包括 YAML 结构、重复字段、重复参数 ID、字段值类型和翻译引用。`locales` 必须引用已声明的参数，翻译字段只支持 `name`、`description`。`bool` 的默认值支持 `true`/`false` 及其带引号形式，其他参数的默认值必须为字符串；`$random(...)` 保持原样，不在 CI 中执行。

现有源文件在镜像检查、交付和 buildscript 执行前校验；最终 LPK 中的 `deploy_params.yml` 也会再次校验，包括 buildscript 生成的文件和发布时提供的已有 LPK。错误包含文件、字段位置和行号，不输出参数默认值。此校验独立于官方商店 lint，私有商店和普通构建同样生效。[部署参数规范](https://developer.lazycat.cloud/spec/deploy-params.html)

## 进度日志

Action 使用 Go 官方 `log/slog` 输出结构化进度，同时不会打印 Secret 值和受保护的构建环境变量。每次运行会先显示执行模式（`docker-image`、`source-build`、`prebuilt-content` 或 `store-publish`），再按实际流程输出以下阶段：

- Docker 版本查询、候选数量、选中的 Tag/版本/digest/平台、镜像交付开始、节流后的 layer 进度和交付结果。
- LPK buildscript 开始、包组装、官方 lint，以及最终 LPK 路径、大小和 SHA256。
- 目标商店、已验证的发布文件、同版本跳过、提交开始和提交结果。

项目 buildscript 的 stdout/stderr 会实时透传，便于定位原生工具缺失等错误。Action 会显示进程退出码，但不会打印 buildscript 正文或受保护的环境变量。

本地 LPK 校验失败时，Action 会在安全范围内给出结构化诊断。例如模板 Manifest 解析失败可显示 `upstream=INVALID_CONFIG`、`op=build.template_manifest`、`path=lzc-manifest.yml` 和限长后的 `message="yaml: line 90: ..."`。路径只有在精确命中项目检查阶段已确认的 package、build 或 Manifest 文件时才会公开；Runner 路径、未知路径、Unicode 日志分隔符和疑似凭据内容都会被隐藏。

## 使用 Skill

可以直接用自然语言要求 Agent，例如：“检查这个 LazyCat 仓库，创建同时发布两个商店的版本化 GitHub Release workflow，并保护 Go Template Manifest。”仓库 Skill 会检查 `package.yml`、`lzc-build.yml`、配置的 Manifest、工具链文件、`.gitignore`、Git 已跟踪的 `*.lpk` 和已有 `.github/` 内容；随后创建或更新 `.github/lazycat-action.yml` 与所需的 `.github/workflows/*.yml`，并报告所有变更文件、验证结果、未决问题和必需的 GitHub Secret 名称，但不会读取 Secret 值。

如果路径、镜像归属、策略、商店或工具链无法从仓库证明，Skill 会在生成项目文件前暂停确认。迁移历史 LPK 时，它先运行 `git ls-files '*.lpk'`，报告已跟踪文件数量和总字节数，并在删除前显示单独、醒目的 STOP。用户拒绝时保留全部文件；批准后只删除清点过的文件，并添加 `*.lpk` 和输出目录 ignore 规则。除非另行提出请求，否则绝不重写 Git 历史或回填旧 Release。

发布 workflow 会显式映射各已启用商店所需的 Secret，不再只依赖 `secrets: inherit`。组织 Secret 必须授权每个新加入的仓库；同名 Secret 的优先级为 Environment > Repository > Organization。

需要带版本号的 Release 文件时，设置 `versioned-release-asset: true`。原始已验证构建输出继续作为 validation Artifact，GitHub Release 使用 `<package-id>-v<version>.lpk`。私有商店接收已验证的 Release Asset URL 和 SHA256；官方商店上传同一份本地已验证 LPK 字节及 SHA256，但不会接收 GitHub Release URL。

Go Template Manifest 永远不会被执行或求值。独立的 `if`、`else`、`end`、`with`、`range` 控制行会连同缩进和 trim marker 被原样保护、恢复，内联表达式保持不变。marker 丢失/冲突、保护后 YAML 无效、目标歧义或模板意外变化时会 fail closed；完成前还会验证控制行和真实构建。

## Runner 架构和 LazyCat 目标架构

Action 的运行机器和 LazyCat 应用目标是两件事：

| 层次 | 支持值 |
|---|---|
| Runner 系统 | Linux |
| Runner CPU | amd64 或 arm64 |
| LazyCat 目标系统 | Linux |
| LazyCat 目标 CPU | 由 `project.target_arch` 配置；默认 amd64，可选 arm64 |
| OCI 检查和复制平台 | 与项目目标一致的 `linux/amd64` 或 `linux/arm64` |

ARM64 self-hosted Runner 使用 ARM64 版本的 Action 二进制，但 buildscript 仍然收到：

```text
LAZYCAT_TARGET_OS=linux
LAZYCAT_TARGET_ARCH=<project.target_arch>
LAZYCAT_TARGET_PLATFORM=linux/<project.target_arch>
```

reusable workflow 支持传入 Linux Runner 标签：

```yaml
jobs:
  lazycat:
    uses: ca-x/lazycat-github-action/.github/workflows/lazycat.yml@v1
    with:
      runner: self-hosted-linux-arm64
      config: .github/lazycat-action.yml
    secrets: inherit
```

上面的标签只是示例，需要在 self-hosted Runner 上自行配置。切换 Runner 不会把 LPK 目标改成 ARM。

## 基本概念

- `package.yml` 保存 package ID、版本、显示信息和 locales。
- `lzc-manifest.yml` 保存应用路由，以及可选的 application 或 service 镜像。
- `lzc-build.yml` 指向 Manifest、内容目录和可选的项目 `buildscript`。
- `.github/lazycat-action.yml` 告诉 Action 它负责哪个版本来源和哪些镜像目标。
- Workflow Artifact 是 GitHub Actions 保留的 CI 产物。
- Release Asset 是挂在 GitHub Release 下的公开版本文件。

Action 默认执行基础 LPK lint。设置 `stores.official.enabled: true` 后会执行懒猫官方 lint profile，同时要求所有受管运行时镜像使用 `delivery.mode: lazycat`。

## Docker 镜像应用快速开始

假设应用有数据库服务 `db` 和真正对外显示页面的 Web 服务 `web`：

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

Action 不会猜测 `web` 是主服务，需要显式配置两个不同职责：

- `update.version_source.image: web` 表示使用 `web` 的镜像版本更新 `package.yml.version`。
- `images[].target: service` 和 `service: web` 表示 Manifest 编辑器只能修改 `services.web.image`。

`db` 已经使用 LazyCat Registry 镜像，但没有出现在 `images` 配置中，因此这套自动化不会修改它。

创建 `.github/lazycat-action.yml`：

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

`allow_downgrade` 默认为 `false`。版本来源镜像完成标签到 SemVer 的映射后，如果候选版本低于当前 `package.yml.version`，Action 会在复制镜像和修改文件前阻止降级。版本相同仍可刷新镜像引用或 digest。只有明确执行回退时才设置为 `true`。

生产环境默认使用 `appstore.api.lazycat.cloud`，建议把 PAT 保存为 GitHub Secret `LZC_API_TOKEN`。历史 workflow 可以继续把原有 lzc-cli 会话 token 保存在 `LAZYCAT_TOKEN`。需要切换 PAT API 环境时，可用 `LZC_API_HOST` 覆盖默认域名。

再添加定时和手动触发 workflow：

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

`strategy: pull` 是默认策略。发现新镜像后，workflow 只更新显式配置的目标，构建并校验 LPK，上传 Workflow Artifact，然后创建或更新 `lazycat/update-all`。

使用 `operation: auto` 时，`workflow_dispatch` 会构建 Git 版本源项目（未提供版本输入时读取 `package.yml.version`），对镜像版本源项目则执行检查；手动显式提供版本始终执行构建。Tag push 执行构建；schedule 对 Git 版本源执行构建，对镜像版本源执行检查。显式 `operation: check` 遇到 `version_source.type: git` 时也会执行构建校验，结果的 `operation` 为 `build`，无需配置镜像。Tag 和 Release 事件仍会拒绝显式 `check`。

如果只想处理一个镜像，可以传 `image-id`：

```yaml
with:
  operation: check
  image-id: web
  config: .github/lazycat-action.yml
```

使用 `strategy: pull` 时，可以单独选择非版本来源镜像，Manifest 会更新，但 package 版本保持不变。direct publish 要求 `image-id` 指向配置的版本来源镜像，因为创建 GitHub Release 必须有新的应用版本。

## Channel 选择规则

| Channel | 选择规则 |
|---|---|
| `stable` | 默认选择最高正式 SemVer，也可显式使用 Docker Hub `updated` 排序 |
| `beta` | 默认选择最高预发布 SemVer，也可显式使用 Docker Hub `updated` 排序 |
| `date` | 将日期格式标签映射为正式 SemVer，也可使用 `semver` 或 Docker Hub `updated` 排序 |
| `nightly` | 在正则匹配结果中选择目标平台 OCI 创建时间最新的镜像 |
| `custom` | 使用正则过滤，并显式选择 `semver`、`created` 或 `updated` 排序 |

Stable 示例：

```yaml
channel: stable
tag_regex: '^v?\d+\.\d+\.\d+$'
exclude_regex: 'windows|arm64'
```

筛选规则必须描述可持续增长的版本族，而不是当前看到的版本。例如只跟踪 v2 应使用 `tag_regex: '^v?2\.\d+\.\d+$'`；`tag_regex: '^2\.2\.0$'` 只会固定一个不可变标签，永远发现不了 2.2.1 或 2.3.0。精确筛选只适用于配合 digest 自增的 `latest` 等可变名称，或明确不需要自动更新的固定版本。候选筛选（`tag_regex`）、版本映射（`version_regex`/`version_template`）和排序（`sort`）必须分开设计。

Beta 示例：

```yaml
channel: beta
tag_regex: '^v?\d+\.\d+\.\d+-(alpha|beta|rc|preview)\.'
```

日期标签示例：

```yaml
channel: date
tag_regex: '^[0-9]{8}$'
version_regex: '^(?P<version>[0-9]{4})(?P<month>[0-9]{2})(?P<day>[0-9]{2})$'
version_template: '{version}.{month}.{day}'
```

`date` 与 `stable` 使用相同的正式版本排序，但会先应用配置的正则和模板映射。
模板展开后，SemVer 的三个数字核心字段会统一去掉前导零，因此
`20260626` 会映射为 `2026.6.26`，`20260101` 会映射为 `2026.1.1`。原有显式消费
补零捕获组的写法（例如 `0*(?P<build>[1-9]\d*)`）仍然兼容。

Docker Hub 更新时间优先示例：

```yaml
channel: stable
sort: updated
tag_regex: '^v?\d+\.\d+\.\d+$'
```

`updated` 使用 Docker Hub 标签元数据 `last_updated`，与 OCI `config.created` 不同：重新指向或重新推送已有标签时，`last_updated` 可以变化而镜像创建时间不变。时间相同先比较映射后的 SemVer，再比较标签名。该模式需要显式启用、目前仅支持 Docker Hub，并且绝不会回退使用创建时间。如果最近更新的标签映射到更低版本，现有 `allow_downgrade: false` 保护仍然生效。

Nightly 示例：

```yaml
channel: nightly
tag_regex: '^nightly(-.*)?$'
```

nightly 版本由选中目标平台镜像的创建时间和 digest 生成，结果仍是合法 SemVer：

```text
0.0.0-nightly.20260710153020.a1b2c3d4e5f6
```

### 可变标签与自动补丁版本

上游只发布 `latest` 等可变标签时，可显式启用基于 digest 的 patch 自增：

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

Action 会比较目标架构的上游 digest 与当前已交付镜像 digest。digest 相同则包版本保持不变，默认成功 no-op；如需仅迁移加速地址，可启用下文的 `delivery.migrate_on_mirror_change`。digest 变化时只递增 patch（`1.4.6` → `1.4.7`），交付新镜像并进入正常的版本化 Release/商店流程。当前包版本必须是没有 prerelease/build metadata 的严格稳定 SemVer。`bump: patch` 不能与 `allow_downgrade`、标签版本映射或非 `custom`/非 `created` 规则组合。

mutable `direct`、`cnb` 和 `mirror` 引用会固定 digest，确保上次状态可追踪；mirror 必须设置 `require_digest_match: true`。官方商店仍强制使用 `delivery.mode: lazycat`。dry-run 会做同样的 digest 比较，但不会复制镜像或写文件。`image-results` 会输出 `currentDigest`、`sourceDigest`、`digestChanged`、`bump`、`previousVersion` 和 `selectedVersion` 供审计。

LazyCat 交付会把选中的源 digest 持久化到 Manifest 的 `upstream` 注释，并使用该 digest 固定的源引用执行远程复制。后续运行直接比较这个基线，不会匿名读取私有 LazyCat Registry。没有基线的旧 LazyCat 引用会做一次已认证、digest 固定的复制，并比较返回的内容寻址引用；外部运行镜像会先迁移到 LazyCat Registry，但不误加版本。只有“旧私有引用且尚无只读基线”的首次 dry-run 会失败关闭，完成一次可信非 dry-run 迁移后即可正常只读检查。

Custom 示例：

```yaml
channel: custom
sort: created
tag_regex: '^edge-'
version_regex: '^edge-(?P<version>\d+\.\d+\.\d+)$'
version_template: '{version}'
```

`version_template` 可以引用 `version_regex` 中的所有命名捕获组：

```yaml
version_regex: '^(?P<version>\d{8})\.0*(?P<build>[1-9]\d*)$'
version_template: '{version}.{build}.0' # 20260603.01 -> 20260603.1.0
```

`version` 捕获组仍然必填。未知占位符或展开后不是合法 SemVer 时会直接失败。配置了正则/模板映射时，三个 SemVer 数字核心字段会在校验前去掉前导零；预发布和构建标识仍遵循严格 SemVer 规则。

镜像发现通过 `github.com/google/go-containerregistry` 完整分页。`max_tags` 和 `max_matching_tags` 省略或设为 `0` 时均为自动发现，不会只因上游超过一万或五万个 tag 就报错。每页先应用 `tag_regex` 和 `exclude_regex`，只保留去重后的匹配名称，读完全部分页再排序。自动发现使用 10 分钟总超时、名称与分页游标共享的 **32 MiB 保留状态计费预算**，默认单页响应不超过 4 MiB。这个预算不是进程总内存上限；预算耗尽、取消或分页失败都会明确报错，不会拿不完整列表继续选版本。

仍可显式设置正数安全上限，两个字段各自最大 `50000`；两者均为正数时，匹配上限不得超过原始上限。原始上限统计所有返回记录，匹配上限只统计筛选后不重复的名称。已有的显式上限继续生效；若之前只是为绕过报错而调大数量，可省略这两个字段或将两者设为 `0`，切换为自动发现。SemVer 从完整候选集排名，跳过缺少 `project.target_arch` 的高版本后继续查找，不截断前 N 个 tag，也不把 Registry 的返回顺序当作更新时间。GHCR 标准标签列表没有时间字段；Docker Hub 的 `sort: updated` 使用 `last_updated`，独立跟随元数据分页，不受全库数量误限，也不以镜像创建时间代替更新时间。`created` 排序仍检查全部候选的目标平台 manifest。OCI index 只选择项目目标平台，原有降级保护不变。

## 镜像交付模式

### 复制到 LazyCat Registry

```yaml
delivery:
  mode: lazycat
```

Action 把选中的源镜像提交给懒猫开发者平台，并把 `Platform` 设置为 `project.target_arch`（默认 `amd64`，可选 `arm64`）。开发者平台执行远端 Registry-to-Registry 复制，返回最终的 `registry.lazycat.cloud/...` 地址。本地 Docker 不参与这次复制。

该模式优先使用 `LZC_API_TOKEN` 中的 PAT；历史 workflow 可以继续使用 `LAZYCAT_TOKEN` 中的 lzc-cli 会话 token。PAT 认证的 `LZC_API_HOST` 默认使用 `appstore.api.lazycat.cloud`，可通过环境变量覆盖。启用官方商店模式时只能使用这种交付方式。

### 复制到 CNB Registry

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

在 GitHub Variables 中设置 `CNB_REPO_SLUG_LOWERCASE`，值为已有的 CNB 仓库路径，例如 `team/app`。将具备制品推送和拉取权限的访问令牌保存为 Secret `CNB_TOKEN`。可复用工作流自动读取变量，调用方通过 `secrets` 传递令牌。组合 Action 通过 `env` 传入两者。可选变量 `CNB_DOCKER_REGISTRY` 默认为 `docker.cnb.cool`。输入参数 `cnb-repo-slug` 和 `cnb-docker-registry` 优先于对应变量。仅配置可信的 Registry 主机，令牌会用于登录该主机。

按 [CNB 制品路径规则](https://docs.cnb.cool/en/artifact/docker.html#push-in-cloud-native-build)，以上两个镜像分别推送至 `docker.cnb.cool/team/app/web` 和 `docker.cnb.cool/team/app/api`，可共用相同标签。单个镜像可省略 `cnb_image`，直接使用 `docker.cnb.cool/team/app`。同一份配置中各镜像的制品路径必须唯一。

Runner 通过 Registry API 按 digest 复制目标架构镜像，核对推送后的摘要，再将 `路径:标签@sha256:…` 写入 Manifest。无需 Docker daemon。dry-run 或引用未变化时跳过推送。请确保运行环境能拉取该镜像。官方商店仍要求 `lazycat`。

Runner 直接复用已存在的层。向 CNB 主机上传大层时，分块从 8 MiB 起步，在 1–16 MiB 之间自适应调整。连续快速确认时增大分块，响应慢或遇到 HTTP 413 时缩小分块。如果回执丢失，先查询服务端已接收的位置再决定是否重传。新一轮运行可复用已完成的层，不会接续上次未完成的上传。无需修改工作流。

为避免上传慢导致源端长时间停读，Runner 在临时空间可用时，先将 64 MiB 到 1 GiB 的压缩层下载到私有临时文件并校验，再上传。每个并行层最多需要 1 GiB 临时空间，其余大小的层直接流式传输。自适应传输遇到源端中断时，可按同一 digest 重开一次源流，无需向 CNB 重传已确认的字节。

遇到 `IMAGE_COPY_FAILED` 时，查看 Actions 日志中的失败阶段和 HTTP 状态码（如有）。若 `CNB_REPO_SLUG_LOWERCASE` 为空，请确认仓库路径设在 **Variables** 中，或通过 `cnb-repo-slug` 直接传入。`CNB_TOKEN` 仍应放在 Secrets 中。

### 可配置的 Registry 镜像源

```yaml
delivery:
  mode: mirror
  require_digest_match: true
```

省略 `image_template` 时，Docker Hub 默认使用 `docker.1ms.run`，GHCR 默认使用 `ghcr.1ms.run`。历史配置可以继续保留手写的 `image_template`；没有环境变量覆盖时不会改变。模板支持 `{tag}`、`{digest}` 和 `{source}`。启用 `require_digest_match` 后，Action 会检查 mirror 中与项目目标平台对应的镜像，只有 digest 与源镜像一致才会修改 Manifest。

mirror 校验不会复制镜像：校验失败使用 `MIRROR_VERIFICATION_FAILED`，复制到懒猫 Registry 或 CNB Registry 失败使用 `IMAGE_COPY_FAILED`。

Reusable workflow 会自动读取名为 `LAZYCAT_DOCKER_MIRROR`、`LAZYCAT_GHCR_MIRROR` 和 `LAZYCAT_REGISTRY_MIRRORS` 的 GitHub Repository/Organization Variables。未定义的 Variable 会解析为空字符串并安全 fallback。调用方也可以通过可选 workflow input 对单次调用进行覆盖：

```yaml
with:
  docker-mirror: mirror.example/docker
  ghcr-mirror: mirror.example/ghcr
  registry-mirrors: quay.io=mirror.example/quay,registry.example.com=mirror.example/registry
```

Composite Action 提供 `docker-mirror`、`ghcr-mirror` 和 `registry-mirrors` inputs，并 fallback 到同名 job/step 环境变量；composite metadata 不能访问 GitHub `vars` 上下文。需要 Repository/Organization Variables 的调用方必须在自己的 workflow 的 `with` 中映射，例如 `docker-mirror: ${{ vars.LAZYCAT_DOCKER_MIRROR }}`。值是不能带 URL scheme 的 Registry/path 前缀。优先级依次为 reusable/composite input（包括由调用方映射的 GitHub Variable）、composite 环境变量、历史 `image_template`、Docker Hub/GHCR 内置默认值。值缺失或为空不是错误。其他 Registry 必须在 `LAZYCAT_REGISTRY_MIRRORS` 中配置映射。

对于使用 `bump: patch` 的可变镜像版本源，默认 `migrate_on_mirror_change: false`，保持兼容：digest 未变时，即使配置的加速地址变化，也继续保留当前运行镜像地址。如需迁移，在对应镜像的 `images[].delivery` 下显式开启：

```yaml
delivery:
  mode: mirror
  require_digest_match: true
  migrate_on_mirror_change: true
```

开启后，下次镜像检查会在 mirror Registry 或仓库路径变化时更新 Manifest，不要求 digest 同时变化。当前运行镜像必须已固定 digest；迁移使用该持久化 digest 作为基线，不要求旧镜像站仍可访问。新镜像站必须通过目标平台和源 digest 校验，才会修改 Manifest。仅地址变化不增加应用版本；dry-run 只报告变化，不写文件。已有 Release 附件和商店版本不会被替换；如需向已安装应用分发使用新地址的 LPK，仍需另行发布新的应用版本。此选项仅适用于 mirror 模式，且必须配置 `require_digest_match: true`。普通版本 tag 的地址更新行为保持不变。

迁移历史项目时，mirror 模式可以从 Manifest 的 `upstream` 注释或已知的内置/自定义 mirror 地址恢复省略的 `source`。例如 `docker.1ms.run/acme/api:v1` 会恢复为 `docker.io/acme/api`。Action 不会回写 `.github/lazycat-action.yml`；无法无歧义恢复上游时，会在查询 Registry 或修改 Manifest 前安全失败。

### 直接使用源镜像

```yaml
delivery:
  mode: direct
```

Manifest 直接使用选中的源镜像，Action 不执行复制。这个模式适合私有商店，或者明确依赖外部 Registry 的部署。

官方商店模式会拒绝 `direct`、`cnb` 和 `mirror`。这三种方式只用于非官方分发。

## Runner 是否需要 Docker

| 场景 | Docker 要求 |
|---|---|
| 检查公开 OCI tag 和 manifest | 不需要 |
| CNB 镜像复制 | 不需要 |
| LazyCat 远端镜像复制 | 不需要 |
| direct 或 mirror 地址更新 | 不需要 |
| reusable workflow 登录私有源 Registry | 需要 Docker CLI；GitHub 托管 Linux Runner 已安装 |
| 项目 buildscript 自己构建 Docker 镜像 | 需要 |
| ARM64 Runner 执行 x64 Dockerfile 的 `RUN` 步骤 | 需要 Docker Buildx 和 QEMU |

只有项目 buildscript 需要 Docker 时才选择 Docker 工具链：

```yaml
with:
  toolchains: docker
  enable-qemu: true
```

私有源 Registry 检查可以配置以下 GitHub Secrets：

```text
REGISTRY=ghcr.io
REGISTRY_USERNAME=<username>
REGISTRY_PASSWORD=<token or password>
```

reusable workflow 使用 `docker/login-action` 写入 Docker 凭据，OCI 客户端会读取这些凭据。它们只负责 Action 侧的镜像检查。lzc-cli 2.0.9 对应的 LazyCat `CopyImage` API 没有源 Registry 用户名、密码或 token 字段，因此 `mode: lazycat` 使用私有源镜像时，还要确保开发者平台本身能够拉取该镜像。

## 认证

LazyCat 镜像复制和官方 LPK 提交优先使用 PAT：

    export LZC_API_TOKEN='your-personal-access-token'

默认生产环境为：

    LZC_API_HOST=appstore.api.lazycat.cloud
    LZC_APPSTORE_COS_DOMAIN=dl.lazycat.cloud

历史 workflow 也可以继续使用原有 lzc-cli 会话 token：

    LAZYCAT_TOKEN='your-existing-lzc-cli-session-token'

两个变量选择的是不同认证协议，不是别名。`LZC_API_TOKEN` 使用 `/sdk/v3/developer` 和 `X-API-Token`；`LAZYCAT_TOKEN` 保留历史开发者接口和 `X-User-Token` 会话认证。两者同时存在时优先使用 `LZC_API_TOKEN`。`LZC_API_HOST` 只作用于 PAT API，默认使用 `appstore.api.lazycat.cloud`。`LZC_APPSTORE_COS_DOMAIN` 只用于 `skip_if_version_exists` 匿名查询，任何凭据都不会发送到该域名。域名覆盖值只填写域名，不包含协议和路径。

reusable workflow 会分别传递 `LZC_API_TOKEN` 和 `LAZYCAT_TOKEN`，由嵌套 Action 保留各自的协议语义；它不会创建、复制或同步 GitHub Secrets。历史 caller 可以只保留 `LAZYCAT_TOKEN`，新 caller 建议只配置 `LZC_API_TOKEN`。本地或直接调用 composite Action 时采用相同的优先级。任何凭据都不得写入仓库配置、workflow 普通输入或日志。

项目构建会执行仓库中的 buildscript。Action 会从 buildscript 环境中移除 LZC_API_HOST、LZC_APPSTORE_COS_DOMAIN、LZC_API_TOKEN、LAZYCAT_TOKEN、Registry 凭据、GitHub token，以及 GitHub output/control 文件路径。带写权限的发布 workflow 应只用于可信分支、tag、定时任务和手动运行，不要把 Secrets 暴露给不可信 Pull Request 代码。

## 发布说明与商店更新说明

Composite Action 和可复用工作流现在统一生成 `changelog`，用于 GitHub Release、官方商店和喵喵商店；自动镜像更新、手动或 tag 构建、商店补发都使用同一套规则。

```yaml
# .github/lazycat-action.yml
release:
  use_github_release_notes: true
  store_changelog_format: plain
  # 可选：覆盖从 package.yml.homepage 推断的 GitHub 仓库。
  # github_repository: owner/repo
  changelog_template: |
    {{.Name}} {{.Tag}}
    {{if .ReleaseNotes}}
    {{.ReleaseNotes}}
    {{else}}
    更新至 {{.Version}}。
    {{end}}
```

| 参数 | 默认值 | 说明 |
|---|---|---|
| `release.use_github_release_notes` | `true` | 复用当前 Release 事件正文，或自动查询 GitHub 同版本 Release。设为 `false` 后跳过两者，直接使用模板。 |
| `release.github_repository` | 自动推断 | 支持 `owner/repo` 或 GitHub 仓库 URL；优先取 `package.yml.homepage` 中的 GitHub 仓库，否则取当前 GitHub Actions 仓库。主页是产品网站或指向其他仓库时可显式配置。 |
| `release.store_changelog_format` | `plain` | 商店说明格式。`plain` 将 Markdown 转成纯文本；`markdown` 原样保留。只影响商店提交。 |
| `release.changelog_template` | Release 正文，否则为 `Release <版本>` | 未显式传入 `changelog` 时使用的 Go `text/template`。 |
| 输入 `changelog-template` | 空 | 本次运行的模板，覆盖配置文件中的 `release.changelog_template`；两种入口均支持。 |
| 输入 `changelog` | 空 | 最终说明原文，优先级最高；提供后跳过自动查询和模板渲染，其中的模板语法保持原样。 |
| 输出 `changelog` | 最终说明 | 保留源 Markdown，用于 GitHub Release 和结果 JSON；商店提交前根据格式设置转换。 |

可用模板变量：`{{.Version}}`（不带 `v` 的应用 SemVer）、`{{.Tag}}`（实际 Release tag，保留组件前缀）、`{{.PackageID}}`、`{{.Name}}`、`{{.Homepage}}`、`{{.Repository}}`（实际查询的 `owner/repo`）、`{{.ReleaseNotes}}`、`{{.ReleaseURL}}`。未找到可用 Release 或关闭自动检测时，`ReleaseNotes` 和 `ReleaseURL` 为空。支持 Go 模板条件和内置函数；Release 正文作为普通文本插入，不会再次执行其中的模板语法。

优先级：显式 `changelog` → 输入 `changelog-template` → 配置 `release.changelog_template` → 默认模板。自动检测开启时，先使用当前匹配版本 Release 事件的非空正文，否则按“实际应用 tag、`v<版本>`、`<版本>`”查询指定仓库，自动去重。不会取 `latest` 或其他版本的说明。Release 缺失、正文为空、处于草稿、无权限或 API 查询失败时，使用模板的回退内容；模板最终只有空白时回退到 `Release <版本>`。模板无效会在配置校验阶段报错。保留多行 Markdown。查询优先使用 `GH_REPO_TOKEN`，否则使用 `GITHUB_TOKEN`；私有上游需要该 token 具备读取权限。

当前 GitHub Actions 仓库在实际发布 tag 上的同版本 Release 已附带本应用 LPK（`<包 ID>-v<版本>.lpk` 或配置的历史输出文件名）时，正文视为最终说明，不再套一次模板，避免商店补发时重复添加标题；API 查询和 Release 事件都遵循此规则。手动创建、尚未附带 LPK 的 Release 正文仍会作为模板数据。显式输入 `changelog` 或 `changelog-template` 可覆盖已有最终说明；关闭 `use_github_release_notes` 后始终使用配置模板。最终说明、显式 changelog 和模板源码均限制为 64 KiB UTF-8 文本，保证能够通过 Action 输入传递；自动获取的正文超过该限制时使用模板回退。保留 Markdown 首行缩进和末尾换行。

商店默认收到纯文本：标题和加粗标记被去除，列表保留条目，链接变为“文字 (URL)”，GitHub 提示如 `[!IMPORTANT]` 变为 `IMPORTANT:`。代码保留内容并去掉围栏；HTML 标签被去除，script/style 内容被忽略。自动获取、模板、显式 `changelog` 和商店补发都在提交时使用同一转换。GitHub Release 和 `changelog` 输出保留源 Markdown，避免补发时二次转换；需要商店保留 Markdown 时设置 `release.store_changelog_format: markdown`。转换前后均限制为 64 KiB，转换后只有空白时回退到 `Release <版本>`。

关闭自动探测、固定使用自己的模板：

```yaml
release:
  use_github_release_notes: false
  changelog_template: '更新至 {{.Version}}。'
```

调用工作流时也可只覆盖本次模板：

```yaml
with:
  changelog-template: |
    {{if .ReleaseNotes}}{{.ReleaseNotes}}{{else}}更新至 {{.Version}}{{end}}
```

## Pull Request 和 Release 工作流

### 默认安全流程：先创建 PR，合并后发布

定时检查使用前面的 `strategy: pull` 配置。再添加一个默认分支 caller：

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

更新 PR 合并后，默认分支 workflow 会重新构建 LPK。如果 `v<package version>` 还没有 Release，workflow 会创建 Release 并上传 LPK。同名 Release Asset 只有在 GitHub 返回的 SHA256 digest 一致时才会复用，digest 不同会直接失败。

### 直接发布

设置：

```yaml
update:
  strategy: publish
```

定时或手动镜像检查成功后，workflow 只提交受管的 package 和 Manifest 文件，commit 带 `[skip ci]`，然后推送当前分支、创建 `v<version>` 并上传 LPK。已有 tag 不会被移动；如果同名 tag 指向其他 commit，workflow 会失败。

直接发布会创建 Git commit、tag、GitHub Release 和 Release Asset。配置了商店时，reusable workflow 随后提交经过校验的 LPK。`strategy: pull` 永远不会发布商店。

定时或手动触发的自动直发开始前，如果启用了官方商店，Action 会通过带认证的开发者 API 查询精确的审核中版本。对于镜像版本源，`stores.official.continue_if_newer_version` 默认是 `true`：真实镜像检查会选择最新候选，并在 mirror 校验、懒猫镜像交付或文件修改之前完成比较。对于可变的 `bump: patch` 版本源，Action 根据 Manifest 中持久化的源 digest 规划候选应用版本：digest 未变时保留当前版本，变化时选择下一 patch。审核中版本等于或高于候选版本时暂停；候选版本更高时，后续自动升级和发布复用同一次选择继续执行。官方上传前，reusable workflow 还会用最终校验过的 LPK 版本再次执行认证比较，避免构建或创建 Release 期间新增的审核绕过门禁。将此选项设为 `false` 可恢复“只要存在审核就暂停”的保守行为。暂停结果会输出 `official-review-pending: true` 和 `official-review-version`；首次检查暂停会停止应用更新、Release 创建和商店对账。最终复查暂停会阻止官方 LPK 上传和审核提交。保活步骤仍可独立记录本次运行。普通 Git 版本源存在待审版本时始终暂停。对于明确配置 `embedded_image` 的 Git 版本源，可显式设置 `stores.official.continue_if_newer_version: true`，在修改文件之前比较选中的稳定镜像版本，官方上传前再比较校验过的 LPK 版本。只有严格高于待审版本才继续。省略该选项或设为 `false` 仍会暂停。无效/非 SemVer 比较、认证错误和远程错误都会安全停止。显式 operation、dry-run、PR 更新及 Tag/Release 发布保持原行为。

## GitHub Release 清理

Reusable workflow 在成功发布后自动清理旧 GitHub Release。默认开启，按发布时间保留最新 **1000 个已发布版本**；预发布版本计入数量，草稿不计入。

```yaml
release:
  cleanup:
    enabled: true
    keep_latest: 1000
```

设置 `enabled: false` 可关闭清理，`keep_latest` 可改为其他正整数。清理使用发布凭据，作用于 `release-repository` 指定的仓库，未指定则为当前仓库。当前 tag 对应的 Release、GitHub 标记的最新 Release、所有草稿和 Git tag 均保留，因此实际保留数量可能高于设定值。删除 Release 也会删除其 GitHub 附件，但不修改喵喵商店和官方商店各自保留的版本。

dry-run、PR、官方审核暂停或发布失败时不清理。清理失败会显示错误，但不撤销已成功的发布。直接调用 composite Action 时会得到 `release-cleanup-enabled`、`release-keep-latest` 输出，调用方需在自己的发布流程中处理清理。

## 商店发布

只有在 workflow 上传或安全复用 GitHub Release Asset，并确认 GitHub 返回的 SHA256 后，才会发布商店。没有 `services` 或 `images` 的静态 Web、Exec 应用同样使用这条发布链。

### 懒猫官方开发者平台

启用官方 lint 和发布：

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
      brief: 面向协作 Agent 的专注工作空间
      description: 展示在应用详情页中的完整介绍。
      keywords: Agent, 协作, 工作空间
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

`create_if_missing: false` 只允许发布到已经存在的应用。允许创建时，`application.name` 默认读取 `package.yml.name`，`language` 默认为 `zh`。官方模式会执行与 lzc-cli 偏好一致的检查，包括 locales、图标不超过 200 KB、SemVer 元数据和 LazyCat Registry 运行镜像。`container_name` 等一般兼容性 warning 仍会展示，但不会阻断构建；只有被分类为官方商店 warning 的问题才会阻断官方发布，而且不会影响仅启用私有商店的 workflow。只要配置了 `direct`、`cnb` 或 `mirror`，就会在发布前失败。

应用信息字段都是可选附加参数。配置 `brief`、`description`、`keywords`、任一值为 true 的支持开关，或任一截图列表时，才会启用带认证的首次信息提交状态判断；只配置 `language`、`name`、`source`、`source_author` 时仍保持原有的仅创建应用行为。两个支持开关默认均为 false。Action 不通过匿名公开目录猜测首次提交，而是区分应用不存在、应用信息缺失、信息已审核和已有待审核任务。已审核的信息不会重复上传；存在待审核任务时，会在上传 LPK 或截图前失败。

截图文件必须先提交并推送到 workflow 会 checkout 的 ref。Agent 可以使用 `agent-browser` 按项目确认的桌面端和移动端 viewport 截图，保存到 `.github/screenshots/` 等仓库目录后再运行 Action。Action 不会下载远程截图 URL。PC 端需要 2-8 张，移动端需要 3-8 张；输入只能是 PNG/JPEG，单张不超过 15 MiB，宽高均须在 320-3840 像素之间。图片会自动居中裁剪为 16:9 并转成 PNG 上传。越出 `project.root` 的路径、符号链接、非普通文件和不安全文件名都会被拒绝；错误只会安全展示仓库相对路径和允许公开的原因，不暴露 runner 路径或凭据。

`skip_if_version_exists: true` 会在 LPK 校验完成后，通过精确包名匿名查询官方商店。版本相同时返回 `published: false`、`skipped: true` 和 `skipReason: version-already-online`。两者均为合法 SemVer、线上版本更高且 `update.allow_downgrade: false` 时，也会安全跳过并返回 `skipReason: online-version-newer`；只有显式设置 `allow_downgrade: true` 才继续执行回退提交。non-SemVer 值只判断精确相等，绝不按字符串猜测顺序。跳过时不会解析开发者 Token，也不会提交 LPK。匿名查询对无 HTTP 状态的连接错误、HTTP 429 和 HTTP 5xx 进行最多三次指数退避尝试；应用不存在时继续发布，其他错误或重试耗尽后安全失败。该选项默认 `false`，`dry-run` 仍然完全不发起远端请求。

设置 `LZC_APPSTORE_COS_DOMAIN` 时，版本查询使用该 COS 域名；未设置时使用生产目录。

LPK 上传超时从 30 秒开始，每次重试翻倍，由 `stores.official.retry.max_upload_timeout` 限制上限（默认 `600s`，最小 `30s`）。默认三次尝试分别允许 30、60、120 秒；增加尝试次数后依次为 240、480、600 秒，之后保持 600 秒。上限设为 `90s` 时则为 30、60、90、90 秒。上传超时和 backoff 等待（`initial_delay`/`max_delay`）分别计算。应用检查和审核提交仍使用原有超时，调用方取消或 deadline 到期会停止上传。

官方发布始终把已验证的本地 LPK 文件作为 multipart 数据上传，绝不会把 GitHub Release URL 发送给官方平台。复用 Release Asset 时，会先把精确版本文件下载到项目目录下并重新校验。

官方重试默认开启（`enabled: true`），默认总共尝试 3 次（首次请求加最多 2 次重试），使用带随机抖动的指数退避，`initial_delay: 2s`、`max_delay: 30s`。设置 `enabled: false` 可关闭重试；只配置 `max_attempts` 即可修改总尝试次数，无需显式开启。启用后，`max_attempts` 为 2-10 且包含首次尝试，`initial_delay` 与 `max_delay` 使用 Go duration 语法。审核前的安全重试会重新检查应用是否存在并重新打开 LPK，但凭据只解析一次。上传/检查阶段可重试无 HTTP 状态的连接/TLS/重置错误、HTTP 429 和 HTTP 5xx；审核创建只重试 HTTP 429。审核阶段的网络错误或 5xx 不会重放，因为服务端可能已经受理这个非幂等请求。取消、deadline 超时、鉴权、权限、NotFound、完整性错误、HTTP 400 和其他 4xx 都不重试。

失败会安全地区分 `store.official.upload` 与 `store.official.review`。Action 绝不打印原始响应正文；对合法 JSON 错误，只会显示经过单行化和长度限制的 `message`、`msg`、字符串 `error` 或嵌套的 `error.message`/`error.msg`，疑似凭据内容会被隐藏。双商店 reusable workflow 中，私有结果会被保留，官方失败降级为 warning，并写入 `store-results.official.failureReason: official-publish-failed`；如果官方商店是唯一目标，失败仍会使 workflow 失败。未启用官方商店时，不运行官方 lint 阻断、预检、凭据解析或发布。


### 喵喵私有商店

应用元数据可以写入配置，凭据不要提交到仓库：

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

配置 GitHub Secrets：

```text
APPSTORE_URL=https://store.example.com
APPSTORE_TOKEN=lcst_...
APP_ID=42
PRIVATE_STORE_GROUP_CODES=ABC123,LATE23
```

`APP_ID` 和 `PRIVATE_STORE_GROUP_CODES` 都是可选项。分组码属于访问凭据，必须以逗号分隔的 GitHub Secret 保存。它只用于匿名查询线上最新版本，由 toolkit 默认通过 `X-Group-Codes` 请求头发送，不会进入 Action inputs、outputs、summary 或结果 JSON。toolkit 会清除 Cookie jar 并禁止重定向，防止分组码被转发到其他来源。

启用 `skip_if_version_exists: true` 后，Action 会在读取 `APPSTORE_TOKEN` 前通过精确包名查询喵喵商店。相等版本和线上更高的 SemVer 分别使用 `version-already-online`、`online-version-newer`，并且每个商店独立判断。无 HTTP 状态的连接错误、HTTP 429 和 HTTP 5xx 会进行最多三次指数退避尝试；应用不存在时继续发布，其他错误或重试耗尽后安全失败。真正发布时，没有 `APP_ID` 就按 `packageId` 精确查找，不存在则创建独立应用。自 v1.3.9 起，显示名称默认不再作为包身份：同名的单实例与多实例包不会共用商店条目。只有为历史包迁移显式设置 `stores.private.resolve_by_name: true`，才会用 `stores.private.name` 调用带 Token 的 `GET /api/v1/apps/by-name?name=...` 回退接口；其唯一可写的同名结果可以保留不同的历史 `packageId`。404 时创建新应用，同名歧义或鉴权错误直接停止。该选项只用于有意迁移，不可用于显示名相同的独立包。提供 `APP_ID` 时，始终先确认该应用的 `packageId` 与 LPK 一致。

### Release/商店对账

定时或手动触发的 `publish` workflow 也会对账 GitHub Release 与两个商店。如果镜像检查没有文件变化，但当前版本缺少 Release 或精确的版本化 Asset，reusable workflow 会执行一次恢复构建，验证 LPK，并补建 Release/Asset。如果当前 Tag 已有精确命名的 `<package-id>-v<version>.lpk`，但某个商店还没有该版本，则下载到项目根目录下，同时校验 GitHub 返回的 `sha256:` digest 与本地重新计算的 SHA256，再用同一份字节补交。已经存在该版本的商店会独立跳过，workflow 绝不会猜测其他文件或版本。

### GitHub Secret 作用域和优先级

reusable workflow 只按名称读取 GitHub Actions Secret，不区分它来自组织还是仓库。组织级 Secret 必须通过 repository access policy 授权给当前仓库，否则工作流无法读取。

同名 Secret 同时存在于多个层级时，更具体的层级优先：Environment Secret 覆盖 Repository Secret，Repository Secret 覆盖 Organization Secret。例如仓库级 `APPSTORE_URL` 会覆盖组织级同名值。组织 Secret 适合提供多个仓库共享的默认值；只有确实需要单仓库覆盖时才创建仓库级同名 Secret。不要在多个层级重复定义同名 Secret，除非这是有意的覆盖关系。

新建应用调用 `POST /api/v1/apps`；已有应用的外部版本调用 `POST /api/v1/apps/{APP_ID}/versions`，两者都发送 JSON。`downloadUrl` 和确认过的 64 位小写 `sha256` 都是必填项。reusable workflow 会把 GitHub 校验过的 SHA 传给发布操作，发布操作重新计算本地 LPK，任何不一致都会失败。URL 必须是真实的 `https://github.com/<owner>/<repo>/releases/download/...` Release Asset 地址。私有商店可以直接记录 Action 提供的 checksum，不需要仅为了重新计算 SHA256 而下载 LPK。相同版本和 SHA256 会幂等返回已有结果；同版本内容不同会失败。

私有商店支持 Docker 的 `lazycat`、`direct`、`mirror`、`cnb` 四种模式，也支持完全没有 Docker 镜像的应用。`direct`、`cnb` 和 `mirror` 应用不能误发官方商店。

## 静态、Exec、Go、Rust 和 TypeScript 的 tag/release 构建

没有 Docker service 的项目使用 Git 作为版本来源：

```yaml
update:
  strategy: pull
  version_source:
    type: git
```

tag 触发和 release 触发二选一。同一个 tag 同时启用两种触发方式会构建两次。

Tag 触发：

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

Release 触发：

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

对于普通的 `v<version>` Tag，Action 会移除前导 `v`。显式提供版本时，匹配的 SemVer 事件 Tag 会原样保留。`client-v0.1.38`、`server-v0.1.44` 这类组件 Tag 必须以匹配的 `-v<version>` 结尾；Action 会保留事件 Tag 作为 Release 标识，并拒绝无关后缀或版本不一致。未显式提供版本时，事件 Tag 必须使用规范的 `v<version>`。随后 Action 更新 `package.yml.version`，运行项目 buildscript，构建并重新打开 LPK，执行 lint，计算 SHA256，然后上传到对应 Release。如果 tag/release checkout 修改了 `package.yml`，Release Asset 上传成功后，workflow 会把该文件同步回默认分支。

### TypeScript 静态 Web 构建

`lzc-build.yml`：

```yaml
buildscript: ./scripts/build.sh
contentdir: ./dist/content
```

`scripts/build.sh`：

```bash
#!/usr/bin/env bash
set -euo pipefail
npm ci
npm run build
rm -rf dist/content
mkdir -p dist/content
cp -R web-dist/. dist/content/
```

workflow 使用 `toolchains: node`，并传 `node-version` 或提交 `.node-version`。

如果 `.github/lazycat-action.yml` 同时声明了 `build.toolchains`，其中的工具链种类必须与 reusable workflow 输入一致。两边都显式填写版本时，版本也必须一致。
`build.toolchains[].version` 只支持 `go`、`node` 和 `rust`；`docker` 必须省略 `version`。

### Go Exec 构建

```bash
#!/usr/bin/env bash
set -euo pipefail
mkdir -p dist/content
CGO_ENABLED=0 \
GOOS="${LAZYCAT_TARGET_OS}" \
GOARCH="${LAZYCAT_TARGET_ARCH}" \
go build -trimpath -ldflags='-s -w' -o dist/content/app ./cmd/app
```

workflow 使用 `toolchains: go`，并传 `go-version` 或在 `go.mod` 中声明 Go 版本。

### Rust Exec 构建

```bash
#!/usr/bin/env bash
set -euo pipefail
cargo build --release --target x86_64-unknown-linux-gnu
mkdir -p dist/content
cp target/x86_64-unknown-linux-gnu/release/example dist/content/app
```

workflow 使用 `toolchains: rust`。可以传 `rust-toolchain`，也可以提交包含 `toolchain.channel` 的 `rust-toolchain.toml`。reusable workflow 会安装 `x86_64-unknown-linux-gnu` 和 `aarch64-unknown-linux-gnu`；buildscript 根据 `LAZYCAT_TARGET_ARCH` 选择 triple，并自行提供需要的交叉链接器。

### Docker buildscript

```bash
#!/usr/bin/env bash
set -euo pipefail
docker buildx build \
  --platform "${LAZYCAT_TARGET_PLATFORM}" \
  --load \
  -t example-build:local .
```

workflow 使用 `toolchains: docker`。ARM64 Runner 的 Dockerfile 构建阶段需要执行 x64 程序时，保留 `enable-qemu: true`。

可直接复制的完整文件位于 [`examples/`](examples/)：

- [`docker-stable-lazycat`](examples/docker-stable-lazycat/.github/lazycat-action.yml) 和 [`docker-mirror`](examples/docker-mirror/.github/lazycat-action.yml)
- [`go-exec`](examples/go-exec/.github/workflows/lazycat.yml) 和 [`rust-exec`](examples/rust-exec/.github/workflows/lazycat.yml)
- [`typescript-static`](examples/typescript-static/.github/workflows/lazycat.yml) 和 [`typescript-exec`](examples/typescript-exec/.github/workflows/lazycat.yml)
- [同时发布官方和私有商店](examples/stores/.github/workflows/lazycat.yml)

示例默认不映射 `LAZYCAT_TOKEN`。新 caller 使用 `LZC_API_TOKEN`；只有尚未迁移 PAT、仍明确依赖 lzc-cli 会话 token 的历史 workflow 才添加旧 Secret。不要把两个凭据同时映射为通用 fallback。

TypeScript Exec 示例要求锁文件中包含 `@yao-pkg/pkg`，并用 `node22-linux-x64` 演示默认的 `amd64` 目标。TypeScript 静态资源通常与 CPU 无关；Go、Rust、TypeScript Exec 和 Docker 构建必须遵循 `LAZYCAT_TARGET_ARCH`/`LAZYCAT_TARGET_PLATFORM`，选择 arm64 的项目需要匹配的工具链和打包运行时。

## 静态和 Exec Manifest 可以没有 services

静态 Web：

```yaml
application:
  subdomain: example
  routes:
    - /=file:///lzcapp/pkg/content
```

Exec：

```yaml
application:
  subdomain: example
  routes:
    - /=exec://8080,/lzcapp/pkg/content/app
```

这类项目不需要 `images` 配置，版本直接来自 tag 或 release。

## Outputs

| Output | 含义 |
|---|---|
| `operation` | 最终执行的 `check`、`build`、`publish-official` 或 `publish-private` 操作 |
| `changed` | 受管项目文件是否变化 |
| `package-id` | LazyCat package ID |
| `package-file` | `package.yml` 绝对路径 |
| `manifest-file` | Manifest 绝对路径 |
| `version` | 去掉前导 `v` 的规范化 SemVer |
| `tag` | 显式提供版本时保留匹配的事件 Tag；否则为规范化的 `v<version>` |
| `lpk-path` | 当前 job 中构建出的 LPK 绝对路径 |
| `sha256` | 64 位小写 LPK SHA256 |
| `download-url` | 发布后确认过的 GitHub Release Asset URL |
| `image-results` | 镜像选择和交付结果 JSON 数组 |
| `store-results` | 官方和私有商店发布结果 JSON 对象 |
| `official-store-enabled` | 配置是否启用官方商店 |
| `official-review-pending` | 是否因官方商店存在审核任务而暂停自动直发 |
| `official-review-version` | 当前官方商店审核中的精确版本号（如有） |
| `private-store-enabled` | 配置是否启用私有商店 |
| `update-strategy` | `pull` 或 `publish` |
| `channel` | 驱动应用版本的镜像 Channel |
| `result-file` | 完整且不含秘密的 JSON 结果文件 |
| `runner-arch` | `amd64` 或 `arm64` |
| `target-platform` | 默认 `linux/amd64`；设置 `project.target_arch: arm64` 时为 `linux/arm64` |

`image-results` 单项示例：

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

正常运行将完整结果写入 `.lazycat-action/result.json`。Action 预览时，`result-file` 指向 Runner 私有临时目录；本地 `plan` 不写结果文件。token、密码、Cookie 和 Authorization 请求头不会写入 outputs 或 step summary。

`store-results` 示例：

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

发现相同线上版本时，对应商店结果改为 `published: false`、`skipped: true`，并且 `version` 与 `onlineVersion` 相同；不会读取写入凭据或调用提交接口。

## Artifact 和 Release Asset 的区别

- 只要本次运行生成了 LPK，就会上传 Workflow Artifact，便于 CI 检查。
- Pull Request 模式到 Artifact 和 PR 为止。
- Release 流程还会把 LPK 挂到 GitHub Release，并返回 `download-url`。
- 私有商店发布使用确认过的 Release Asset URL 和本地 SHA256，让商店直接信任提供的 digest，不必为了重新计算而下载文件。

## Dry run

```yaml
with:
  operation: check
  config: .github/lazycat-action.yml
  dry-run: true
```

Dry run 会选择版本并返回计划中的镜像地址，但不会复制镜像、修改项目文件、运行 buildscript、创建 PR 或创建 Release。

完整目标行为见[设计规格](docs/superpowers/specs/2026-07-10-lazycat-github-action-design.md)。
