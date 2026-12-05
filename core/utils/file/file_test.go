package file

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetCurrentPath(t *testing.T) {

	fmt.Println(GetCurrentPath())

}

func TestGetCurrentAbPath(t *testing.T) {
	fmt.Println("GetTmpDir（当前系统临时目录） = ", GetTmpDir())
	fmt.Println("GetCurrentAbPathByExecutable（仅支持go build） = ", GetCurrentAbPathByExecutable())
	fmt.Println("GetCurrentAbPathByCaller（仅支持go run） = ", GetCurrentAbPathByCaller())
	fmt.Println("GetCurrentAbPath（最终方案-全兼容） = ", GetCurrentAbPath())
}

func TestIsDir(t *testing.T) {
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "sample.txt")
	require.NoError(t, os.WriteFile(tmpFile, []byte("hello"), 0644))

	isDir, err := IsDir(tmpDir)
	assert.NoError(t, err)
	assert.True(t, isDir)

	isDir, err = IsDir(tmpFile)
	assert.NoError(t, err)
	assert.False(t, isDir)

	isDir, err = IsDir(filepath.Join(tmpDir, "not_exists"))
	assert.Error(t, err)
	assert.False(t, isDir)
}

func TestGetTmpDirAndWriteFile(t *testing.T) {
	// Linux/macOS 下即使未设置 TEMP/TMP，GetTmpDir 也不应退化为 "."
	t.Setenv("TEMP", "")
	t.Setenv("TMP", "")
	tmpDir := GetTmpDir()
	assert.NotEmpty(t, tmpDir)
	assert.NotEqual(t, ".", tmpDir)
	assert.True(t, filepath.IsAbs(tmpDir))

	// WriteFile 正常写入与无效路径返回 error 而不 panic
	okPath := filepath.Join(t.TempDir(), "out.txt")
	assert.NoError(t, WriteFile(okPath, "content-123"))
	got, err := os.ReadFile(okPath)
	require.NoError(t, err)
	assert.Equal(t, "content-123", string(got))

	badPath := filepath.Join(t.TempDir(), "no_such_dir", "out.txt")
	assert.NotPanics(t, func() {
		assert.Error(t, WriteFile(badPath, "content"))
	})

	// ExistFile 对父路径为普通文件（ENOTDIR）的非法路径应返回 false，而不是误判为存在
	assert.True(t, ExistFile(okPath))
	assert.False(t, ExistFile(filepath.Join(okPath, "child")))

	// isSubPath 按目录边界判断，避免把 /tmpfs/app 误判在 /tmp 下
	assert.True(t, isSubPath("/tmp", "/tmp"))
	assert.True(t, isSubPath("/tmp", "/tmp/go-build123/exe"))
	assert.False(t, isSubPath("/tmp", "/tmpfs/app"))
	assert.False(t, isSubPath("/tmp", "/tmp-deploy/bin"))
}
