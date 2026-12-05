package system

import (
	"go/build"
	"os"
	"path/filepath"
	"runtime"

	"github.com/treeyh/soc-go-common/core/consts"
)

// IsLinux 判断当前系统是否为linux
func IsLinux() bool {
	return runtime.GOOS == consts.GOOSLinux
}

// IsMac 判断当前系统是否为mac
func IsMac() bool {
	return runtime.GOOS == consts.GOOSMac
}

// IsWindows 判断当前系统是否为windows
func IsWindows() bool {
	return runtime.GOOS == consts.GOOSWindows
}

// GetGOPATHs returns all paths in GOPATH variable.
func GetGOPATHs() []string {
	gopath := os.Getenv("GOPATH")
	if gopath == "" {
		gopath = build.Default.GOPATH
	}
	return filepath.SplitList(gopath)
}
