package githubio

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/ca-x/lazycat-github-action/internal/action"
	"github.com/ca-x/lazycat-github-action/internal/diagnostic"
)

// Report uses the same outcome and safe fields in the terminal and GitHub.
type Report struct {
	Chinese  bool
	Markdown bool
	Elapsed  time.Duration
}

func (r Report) Text(en, zh string) string {
	if r.Chinese {
		return zh
	}
	return en
}

func (r Report) Hint(code string) string {
	t := r.Text
	switch code {
	case action.CodeConfigInvalid:
		return t("Check the config path (with.config) and YAML. Run lazycat-action doctor; for a new source project, run lazycat-action init.", "检查 with.config 路径和 YAML，运行 lazycat-action doctor。新源码项目可用 lazycat-action init 初始化。")
	case action.CodeBuildFailed, action.CodeLPKInvalid:
		return t("Check the first buildscript or lint error, contentdir, toolchains and target architecture. Reproduce with lazycat-action build.", "查看最早的构建脚本或 lint 报错，检查 contentdir、工具链和目标架构，用 lazycat-action build 复现。")
	case action.CodeVersionNotFound, action.CodeVersionDowngradeBlocked:
		return t("Compare package.yml version with the tag and channel filters. Preview with lazycat-action plan.", "核对 package.yml 版本、Tag 和通道筛选规则，用 lazycat-action plan 预览。")
	case action.CodeImageCopyFailed, action.CodeMirrorVerificationFailed, action.CodePlatformNotFound:
		return t("Check the source registry, target architecture and delivery permissions. Keep digest verification enabled.", "检查源仓库、目标架构和镜像交付权限，保留 digest 校验。")
	case action.CodeReleaseAssetMissing:
		return t("Verify the Release asset URL, filename and SHA256 before retrying.", "重试前请核对 Release 资产的下载地址、文件名与 SHA256。")
	case action.CodeStoreAuthFailed, action.CodeStorePublishFailed:
		return t("Check store credentials, package ownership and review status before retrying.", "重试前请核对商店凭据、应用归属和审核状态。")
	case action.CodeProjectUnsupported:
		return t("Check package.yml, lzc-build.yml and the configured manifest.", "检查 package.yml、lzc-build.yml 和配置的 Manifest。")
	}
	return ""
}

func (r Report) outcome(v action.Result) (string, string) {
	t := r.Text
	switch {
	case v.DryRun:
		if !r.Markdown {
			return t("Plan only", "仅预览"), t("No files changed. Local build packages the current checkout, not planned updates.", "未修改文件。本地 build 仅打包当前项目，不应用预览中的更新。")
		}
		return t("Dry run · plan only", "Dry Run · 仅预览"), t("No build or publication. Review the plan before disabling dry-run.", "未执行构建或发布。确认计划后可关闭 dry-run。")
	case v.OfficialReviewPending:
		return t("Paused · official review pending", "已暂停 · 等待官方审核"), t("Wait for the current review before retrying.", "请等待当前版本审核完成。")
	case v.BuildRequired:
		return t("Build planned", "已安排构建"), ""
	case strings.HasPrefix(v.Operation, "publish-"):
		var stores map[string]struct {
			Skipped, Published bool
			SkipReason         string
		}
		if json.Unmarshal(v.StoreResults, &stores) == nil {
			st := stores[strings.TrimPrefix(v.Operation, "publish-")]
			if st.Skipped {
				var reason string
				switch st.SkipReason {
				case "version-already-online":
					reason = t("This version is already online.", "该版本已上架。")
				case "online-version-newer":
					reason = t("The online version is newer.", "线上版本更新。")
				}
				return t("Store submission skipped", "已跳过商店提交"), reason
			}
			if st.Published {
				return t("Store submission succeeded", "商店提交成功"), ""
			}
		}
		return t("Store check completed", "商店检查完成"), ""
	case v.LPKPath != "":
		return t("LPK built and verified", "LPK 已构建并校验"), ""
	case v.LicenseChanged:
		return t("License updated · no image build", "仅更新许可信息 · 无需镜像构建"), ""
	case !v.Changed:
		return t("Up to date · no build needed", "已是最新版本 · 无需构建"), ""
	default:
		return t("Update detected", "检测到更新"), ""
	}
}

func (r Report) Write(w io.Writer, v action.Result) error {
	if w == nil {
		return fmt.Errorf("summary writer is required")
	}
	t := r.Text
	title, note := r.outcome(v)
	var b strings.Builder
	if r.Markdown {
		b.WriteString("## ")
	}
	fmt.Fprintf(&b, "LazyCat · %s\n\n", title)
	if r.Markdown {
		b.WriteString(t("| Field | Value |\n", "| 项目 | 结果 |\n") + "| --- | --- |\n")
	}
	row := func(key, value string) {
		value = diagnostic.SafeDetail(value)
		if value == "" {
			return
		}
		if r.Markdown {
			value = strings.NewReplacer("`", "ʼ", "|", "｜").Replace(value)
			fmt.Fprintf(&b, "| %s | `%s` |\n", key, value)
		} else {
			fmt.Fprintf(&b, "%s: %s\n", key, value)
		}
	}
	row(t("Application", "应用"), v.PackageID)
	version := v.Version
	if v.PreviousVersion != "" && v.PreviousVersion != version {
		version = v.PreviousVersion + " → " + version
	}
	row(t("Version", "版本"), version)
	row(t("Operation", "操作"), v.Operation)
	row(t("Project", "项目类型"), string(v.ProjectKind))
	if v.RunnerArch != "" && "linux/"+v.RunnerArch != v.TargetPlatform {
		row(t("Runner", "运行平台"), "linux/"+v.RunnerArch)
	}
	row(t("Target", "目标平台"), v.TargetPlatform)
	row(t("Version source", "版本来源"), string(v.VersionSource))
	row(t("Channel", "通道"), v.Channel)
	row(t("Review version", "审核版本"), v.OfficialReviewVersion)
	if v.DryRun && v.Operation == "check" {
		row(t("Changes planned", "计划变更"), fmt.Sprint(v.Changed))
		row(t("Update strategy", "更新策略"), v.UpdateStrategy)
		var images []struct{ ID, Tag, DeliveryMode string }
		if json.Unmarshal(v.ImageResults, &images) == nil && len(images) > 0 {
			row(t("Image targets", "镜像目标数"), fmt.Sprint(len(images)))
			for _, image := range images[:min(len(images), 5)] {
				row(t("Selection", "选中镜像"), fmt.Sprintf("%s → %s (%s)", image.ID, image.Tag, image.DeliveryMode))
			}
			if len(images) > 5 {
				row(t("More targets", "其余目标数"), fmt.Sprint(len(images)-5))
			}
		}
	}
	if (v.DryRun || v.BuildRequired) && !strings.HasPrefix(v.Operation, "publish-") {
		row(t("Configured output", "配置的输出路径"), diagnostic.SafePath(v.PlannedOutput))
	}
	if v.LPKPath != "" {
		path := v.PlannedOutput
		if path == "" || strings.HasPrefix(v.Operation, "publish-") {
			path = filepath.Base(v.LPKPath)
		}
		row("LPK", diagnostic.SafePath(path))
		row("SHA256", v.SHA256)
	}
	if len(v.Warnings) > 0 {
		row(t("Warnings", "警告数"), fmt.Sprint(len(v.Warnings)))
		for _, warning := range v.Warnings[:min(len(v.Warnings), 3)] {
			row(t("Warning code", "警告码"), warning.Code)
		}
	}
	if r.Elapsed > 0 {
		row(t("Step time", "步骤耗时"), r.Elapsed.Round(time.Microsecond).String())
	}
	if note != "" {
		fmt.Fprintf(&b, "\n%s\n", note)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
