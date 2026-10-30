package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/procs"
)

// realSys 是真机上的 layer.Sys：只有服务重启（setprop）与放置载荷后的 restorecon 调外部命令，
// 其余（pidof、uptime、chattr -i、chown）都在进程内完成，常态每轮不创建子进程。
type realSys struct {
	env   paths.Env
	sleep func(time.Duration)
}

func (s *realSys) ThermaldPIDs() []int { return procs.PIDsOf(s.env, "mi_thermald") }

func (s *realSys) Setprop(key, val string) error {
	p, ok := s.tool("setprop")
	if !ok {
		return nil
	}
	return exec.Command(p, key, val).Run()
}

func (s *realSys) Restorecon(dir string) {
	if p, ok := s.tool("restorecon"); ok {
		exec.Command(p, "-RF", dir).Run()
	}
}

func (s *realSys) SleepHalfSecond() { s.sleep(500 * time.Millisecond) }

func (s *realSys) Uptime() int64 { return nodes.Uptime(s.env) }

// ioctl 编号与 FS_IMMUTABLE_FL 取自 linux/fs.h（arm64 与 amd64 相同）。
const (
	fsIocGetFlags   = 0x80086601
	fsIocSetFlags   = 0x40086602
	fsImmutableFlag = 0x00000010
)

// Chattr 等价于 chattr -i：去掉不可变位，失败忽略。
func (s *realSys) Chattr(path string) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return
	}
	defer syscall.Close(fd)
	var flags int32
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), fsIocGetFlags, uintptr(unsafe.Pointer(&flags))); e != 0 {
		return
	}
	if flags&fsImmutableFlag == 0 {
		return
	}
	flags &^= fsImmutableFlag
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), fsIocSetFlags, uintptr(unsafe.Pointer(&flags)))
}

// Chown 等价于 chown root:system（system 组 GID 1000），失败忽略。
func (s *realSys) Chown(path string) { os.Chown(path, 0, 1000) }

// tool 决定外部命令的执行路径；ok=false 表示这次调用不执行任何命令。
//
// 设了 XTC_TOOLBIN（离线测试与对拍）时只执行该目录下的同名替身，没有替身就什么都不做：
// 2026-10-30 在 Eta 的 Debian 里跑对拍、接着在 Android 上跑隔离实例，两次都因为命令落到宿主
// 真实的 /system/bin 上，把手机的 mi_thermald 重启了（见 docs/daemon-v3.md 验收记录）。
// 真机（没有 ToolBin、没有 Sysroot）沿用旧规则：优先 /system/bin，找不到再按 PATH 查。
func (s *realSys) tool(name string) (string, bool) {
	if s.env.ToolBin != "" {
		if p := filepath.Join(s.env.ToolBin, name); nodes.IsFile(p) {
			return p, true
		}
		return "", false
	}
	if s.env.Sysroot == "" {
		if p := "/system/bin/" + name; nodes.IsFile(p) {
			return p, true
		}
		return name, true
	}
	return "", false
}
