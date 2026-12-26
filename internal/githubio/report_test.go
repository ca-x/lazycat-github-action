package githubio_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ca-x/lazycat-github-action/internal/action"
	"github.com/ca-x/lazycat-github-action/internal/githubio"
)

func TestSummaryOutcomes(t *testing.T) {
	for _, tc := range []struct {
		v      action.Result
		en, zh string
	}{
		{action.Result{OfficialReviewPending: true}, "official review pending", "等待官方审核"},
		{action.Result{Operation: "check"}, "no build needed", "无需构建"},
		{action.Result{DryRun: true, Operation: "check", ImageResults: json.RawMessage(`[{"id":"app","tag":"v2","deliveryMode":"direct"}]`)}, "app → v2 (direct)", "选中镜像"},
		{action.Result{Operation: "publish-private", StoreResults: json.RawMessage(`{"private":{"skipped":true,"skipReason":"online-version-newer"}}`)}, "online version is newer", "线上版本更新"},
		{action.Result{Operation: "publish-official", StoreResults: json.RawMessage(`{"official":{"published":true}}`)}, "submission succeeded", "提交成功"},
	} {
		for _, zh := range []bool{false, true} {
			var b strings.Builder
			report := githubio.Report{Chinese: zh, Markdown: true}
			if err := report.Write(&b, tc.v); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(b.String(), report.Text(tc.en, tc.zh)) || strings.Contains(b.String(), "``") {
				t.Error(b.String())
			}
		}
	}
}

func TestSummaryDoesNotRenderUntrustedMarkdown(t *testing.T) {
	var b strings.Builder
	v := action.Result{PackageID: "fixture`|\n## untrusted", Operation: "publish-private", StoreResults: json.RawMessage(`{"private":{"skipped":true,"skipReason":"[inject](URL)"}}`), LPKPath: "/private/directory/app.lpk", Changelog: "changelog-secret"}
	if err := (githubio.Report{Markdown: true}).Write(&b, v); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"`|", "\n## untrusted", "inject", "/private/", "changelog-secret"} {
		if strings.Contains(b.String(), bad) {
			t.Error(b.String())
		}
	}
}
