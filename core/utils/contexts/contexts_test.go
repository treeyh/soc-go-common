package contexts

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCloneContext(t *testing.T) {
	type ctxKey string
	const key ctxKey = "trace"

	parent, cancel := context.WithTimeout(context.WithValue(context.Background(), key, "v1"), time.Minute)
	cloned := CloneContext(parent)
	cancel()

	// 保留父 context 值，但隔离取消与截止时间
	assert.Equal(t, "v1", cloned.Value(key))
	assert.Nil(t, cloned.Done())
	assert.NoError(t, cloned.Err())
	_, ok := cloned.Deadline()
	assert.False(t, ok)

	// CloneContext(nil) 不应返回包裹 nil 导致 .Value() panic 的上下文
	assert.NotPanics(t, func() {
		c := CloneContext(nil)
		assert.NotNil(t, c)
		assert.Nil(t, c.Value(key))
	})
}
