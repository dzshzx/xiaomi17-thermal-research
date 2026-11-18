package paths

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRemoveFiles(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(t *testing.T, dir string)
		names   []string
		removed []string
		kept    []string // 调用后仍须存在（Lstat 可见）的路径
	}{
		{
			name:    "普通文件被删",
			setup:   func(t *testing.T, dir string) { write(t, dir, "a.sh") },
			names:   []string{"a.sh"},
			removed: []string{"a.sh"},
		},
		{
			name: "目录被跳过",
			setup: func(t *testing.T, dir string) {
				if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			names: []string{"d"},
			kept:  []string{"d"},
		},
		{
			name: "悬空符号链接被删",
			setup: func(t *testing.T, dir string) {
				if err := os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, "link")); err != nil {
					t.Fatal(err)
				}
			},
			names:   []string{"link"},
			removed: []string{"link"},
		},
		{
			name:  "不存在的忽略",
			setup: func(t *testing.T, dir string) {},
			names: []string{"none.sh", "sub/none.js"},
		},
		{
			name: "按清单顺序返回",
			setup: func(t *testing.T, dir string) {
				if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
					t.Fatal(err)
				}
				write(t, dir, "sub/z.js")
				write(t, dir, "b.sh")
				write(t, dir, "a.sh")
			},
			names:   []string{"sub/z.js", "missing.sh", "b.sh", "sub", "a.sh"},
			removed: []string{"sub/z.js", "b.sh", "a.sh"},
			kept:    []string{"sub"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tc.setup(t, dir)
			got := removeFiles(dir, tc.names)
			if !slices.Equal(got, tc.removed) {
				t.Fatalf("removed = %q, want %q", got, tc.removed)
			}
			for _, f := range tc.removed {
				if _, err := os.Lstat(filepath.Join(dir, f)); !os.IsNotExist(err) {
					t.Errorf("%s 仍存在 (err=%v)", f, err)
				}
			}
			for _, f := range tc.kept {
				if _, err := os.Lstat(filepath.Join(dir, f)); err != nil {
					t.Errorf("%s 不应被删: %v", f, err)
				}
			}
		})
	}
}

func TestCleanObsolete(t *testing.T) {
	dir := t.TempDir()
	if got := CleanObsolete(dir); got != "" {
		t.Fatalf("空目录 = %q, want \"\"", got)
	}
	if err := os.Mkdir(filepath.Join(dir, "webroot"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "clean.sh")
	write(t, dir, "webroot/ui.js")
	write(t, dir, "status.sh")
	write(t, dir, "module.prop") // 清单外的文件不动
	if got, want := CleanObsolete(dir), "cleaned: status.sh webroot/ui.js clean.sh"; got != want {
		t.Fatalf("CleanObsolete = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "module.prop")); err != nil {
		t.Fatalf("清单外文件被删: %v", err)
	}
}

func write(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}
