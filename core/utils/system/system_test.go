package system

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetGOPATHs(t *testing.T) {
	t.Setenv("GOPATH", "/custom/go1"+string(filepath.ListSeparator)+"/custom/go2")
	assert.Equal(t, []string{"/custom/go1", "/custom/go2"}, GetGOPATHs())

	t.Setenv("GOPATH", "")
	paths := GetGOPATHs()
	assert.NotEmpty(t, paths)
	assert.NotEmpty(t, paths[0])
}
