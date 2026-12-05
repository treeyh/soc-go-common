package uuid

import (
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewUuid(t *testing.T) {
	uid1 := NewUuid()
	uid2 := NewUuid()
	assert.Len(t, uid1, 32)
	assert.NotContains(t, uid1, "-")
	_, err := hex.DecodeString(uid1)
	assert.NoError(t, err)
	assert.NotEqual(t, uid1, uid2)
}
