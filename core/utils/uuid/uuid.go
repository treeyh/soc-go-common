package uuid

import (
	"strings"

	"github.com/google/uuid"
)

func NewUuid() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")
}
