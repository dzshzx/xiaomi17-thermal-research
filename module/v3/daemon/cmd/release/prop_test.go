package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStampRewritesOnlyTheVersionLines(t *testing.T) {
	prop := "id=x\nname=温控\nversion=v0.0.0-dev\nversionCode=0\nauthor=a\n"
	got, err := stamp([]byte(prop), semver{3, 0, 9})
	if want := "id=x\nname=温控\nversion=v3.0.9\nversionCode=3009\nauthor=a\n"; err != nil || string(got) != want {
		t.Errorf("得到 %q（%v），应为 %q", got, err, want)
	}
	for _, missing := range []string{"id=x\nversionCode=0\n", "id=x\nversion=v0\nversionCodes=1\n"} {
		if _, err := stamp([]byte(missing), semver{3, 0, 9}); err == nil || !strings.Contains(err.Error(), "module.prop 缺少") {
			t.Errorf("%q 应报缺行：%v", missing, err)
		}
	}
	if _, err := stamp([]byte(prop), semver{3, 0, 100}); err == nil {
		t.Error("超出公式范围的版本不应写进 module.prop")
	}
}

// 读回核对只认包里真实写着的值：版本或 versionCode 不对、没有 module.prop、不是 ZIP 都报错。
func TestCheckStampedReadsThePackageBack(t *testing.T) {
	dir := t.TempDir()
	pack := func(name string, entries ...entry) string {
		t.Helper()
		data, err := writeZip(entries)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	v := semver{3, 0, 9}
	good := pack("good.zip", entry{"module.prop", 0o644, []byte("id=x\nversion=v3.0.9\nversionCode=3009\n")})
	if err := checkStamped(good, v); err != nil {
		t.Errorf("写对的包被拒：%v", err)
	}
	cases := map[string]struct {
		path string
		want string
	}{
		"版本不对":           {pack("v.zip", entry{"module.prop", 0o644, []byte("version=v3.0.8\nversionCode=3009\n")}), `version 是 "v3.0.8"`},
		"versionCode 不对": {pack("c.zip", entry{"module.prop", 0o644, []byte("version=v3.0.9\nversionCode=3008\n")}), `versionCode 是 "3008"`},
		"没有 module.prop": {pack("none.zip", entry{"service.sh", 0o755, []byte("#!/bin/sh\n")}), "读不到 module.prop"},
		"不是 ZIP":         {filepath.Join(dir, "missing.zip"), "missing.zip"},
	}
	for name, c := range cases {
		if err := checkStamped(c.path, v); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：%v，应含 %q", name, err, c.want)
		}
	}
}
