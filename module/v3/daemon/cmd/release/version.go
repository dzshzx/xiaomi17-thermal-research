package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// semver 是一个纯 X.Y.Z 版本。
type semver struct{ major, minor, patch int }

// pureTag 是参与算版本的 tag：v 加三段不带前导零的数字，没有前后缀。
var pureTag = regexp.MustCompile(`^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

// parseTag 解析纯 vX.Y.Z tag；其他写法返回 false。
func parseTag(tag string) (semver, bool) {
	m := pureTag.FindStringSubmatch(tag)
	if m == nil {
		return semver{}, false
	}
	n := func(s string) int { v, _ := strconv.Atoi(s); return v }
	return semver{n(m[1]), n(m[2]), n(m[3])}, true
}

// parseVersion 解析命令行给的版本，可带或不带开头的 v。
func parseVersion(text string) (semver, error) {
	if v, ok := parseTag("v" + strings.TrimPrefix(text, "v")); ok {
		return v, nil
	}
	return semver{}, fmt.Errorf("版本须是 X.Y.Z 三段数字: %q", text)
}

func (v semver) String() string { return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch) }

func (v semver) tag() string { return "v" + v.String() }

func (v semver) less(o semver) bool {
	if v.major != o.major {
		return v.major < o.major
	}
	if v.minor != o.minor {
		return v.minor < o.minor
	}
	return v.patch < o.patch
}

// highest 取 tags 里最高的纯 vX.Y.Z；没有时第二个返回值为 false。
func highest(tags []string) (semver, bool) {
	var top semver
	found := false
	for _, tag := range tags {
		if v, ok := parseTag(strings.TrimSpace(tag)); ok && (!found || top.less(v)) {
			top, found = v, true
		}
	}
	return top, found
}

// bump 按档位升一档：patch 末段加一；minor 中段加一、末段归零；major 首段加一、后两段归零。
func (v semver) bump(kind string) (semver, error) {
	switch kind {
	case "patch":
		return semver{v.major, v.minor, v.patch + 1}, nil
	case "minor":
		return semver{v.major, v.minor + 1, 0}, nil
	case "major":
		return semver{v.major + 1, 0, 0}, nil
	}
	return semver{}, usageError("bump 只能是 patch、minor 或 major: " + kind)
}

// code 是 KernelSU 的 versionCode：major×1000 + minor×100 + patch。历次发布都合这个公式（v2.0.14 是 2014，
// v3.0.8 是 3008）；为保证随版本单调递增，minor 不超过 9、patch 不超过 99，超出就拒绝发版。
func (v semver) code() (int, error) {
	if v.minor > 9 || v.patch > 99 {
		return 0, fmt.Errorf("v%s 超出 versionCode 公式的范围（minor ≤ 9，patch ≤ 99），先改公式再发版", v)
	}
	return v.major*1000 + v.minor*100 + v.patch, nil
}

// next 打印这次要发的版本，每行一个 key=value，可直接追加到 $GITHUB_OUTPUT：previous（基线 tag，没有时为空）、
// version、tag、version_code，以及 head_tag（HEAD 已带的纯 vX.Y.Z tag，没有时为空）。
// HEAD 没带纯 tag 时在最高的纯 tag 上按 --bump 升一档；带着时沿用它（上次发版打了 tag 但没发完，续跑），
// 基线是比它低的最高纯 tag。HEAD 的版本是否已经发布由发版工作流查 GitHub Release 决定。
func next(root string, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("release version", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	kind := flags.String("bump", "patch", "")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		return usageError("用法: release version [--bump patch|minor|major]")
	}
	if _, err := (semver{}).bump(*kind); err != nil {
		return err
	}
	tags, err := git(root, "tag", "--list", "v*")
	if err != nil {
		return err
	}
	headTags, err := git(root, "tag", "--points-at", "HEAD")
	if err != nil {
		return err
	}
	previous, v, resume, err := plan(strings.Fields(tags), strings.Fields(headTags), *kind)
	if err != nil {
		return err
	}
	code, err := v.code()
	if err != nil {
		return err
	}
	headTag := ""
	if resume {
		headTag = v.tag()
	}
	_, err = fmt.Fprintf(stdout, "previous=%s\nversion=%s\ntag=%s\nversion_code=%d\nhead_tag=%s\n",
		previous, v, v.tag(), code, headTag)
	return err
}

// plan 定这次的版本与基线 tag；resume 为真表示沿用 HEAD 已带的纯 tag。
func plan(tags, headTags []string, kind string) (previous string, v semver, resume bool, err error) {
	if head, ok := highest(headTags); ok {
		return below(tags, head), head, true, nil
	}
	base, found := highest(tags)
	if found {
		previous = base.tag()
	}
	v, err = base.bump(kind)
	return previous, v, false, err
}

// below 是 tags 里低于 v 的最高纯 tag；没有时为空串。
func below(tags []string, v semver) string {
	var lower []string
	for _, tag := range tags {
		if t, ok := parseTag(strings.TrimSpace(tag)); ok && t.less(v) {
			lower = append(lower, tag)
		}
	}
	if top, found := highest(lower); found {
		return top.tag()
	}
	return ""
}

// git 在仓根运行 git，返回标准输出；失败时带上标准错误。
func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
