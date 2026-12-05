package slice

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestSliceUniqueString(t *testing.T) {

	ss := []string{"aaa", "bbb", "aacc", "bbb", "ccc"}
	ss = SliceUniqueString(ss)
	assert.Equal(t, ss, []string{"aaa", "bbb", "aacc", "ccc"}, "SliceUniqueString error.")

	ii := []int64{1, 2, 3, 1}
	ii = SliceUniqueInt64(ii)
	assert.Equal(t, ii, []int64{1, 2, 3}, "SliceUniqueString error.")

	r := ContainString("aaaabbbb", ss)

	assert.True(t, r, "ContainString error.")

}

func TestContainSafetyNoPanic(t *testing.T) {
	// 1. list == nil 返回 ObjectNotArray，不 panic
	assert.NotPanics(t, func() {
		ok, err := Contain(nil, "a")
		assert.False(t, ok)
		assert.NotNil(t, err)
	})

	// 2. 不可比较类型（slice/map）不触发 comparing uncomparable type panic
	assert.NotPanics(t, func() {
		ok, err := Contain([][]int{{1, 2}, {3, 4}}, []int{3, 4})
		assert.Nil(t, err)
		assert.True(t, ok)

		assert.True(t, ContainIface([]int{1, 2}, []interface{}{[]int{1, 2}}))
		assert.False(t, ContainIface(map[string]int{"a": 1}, []interface{}{map[string]int{"a": 2}}))
	})

	// 3. Map 分支传入 nil 或不匹配的 key 类型不应 panic
	m := map[string]int{"k1": 1}
	assert.NotPanics(t, func() {
		ok, err := Contain(m, nil)
		assert.Nil(t, err)
		assert.False(t, ok)

		ok, err = Contain(m, 123)
		assert.Nil(t, err)
		assert.False(t, ok)

		ok, err = Contain(m, "k1")
		assert.Nil(t, err)
		assert.True(t, ok)
	})

	// 4. 含 interface{} 字段的复合类型包裹不可比较值，以及 map[any]V 传入不可哈希 key 均不应 panic
	type box struct {
		V interface{}
	}
	assert.NotPanics(t, func() {
		ok, err := Contain([]box{{V: []int{1, 2}}}, box{V: []int{1, 2}})
		assert.Nil(t, err)
		assert.True(t, ok)

		assert.True(t, ContainIface([1]interface{}{[]int{1}}, []interface{}{[1]interface{}{[]int{1}}}))

		ok, err = Contain(map[interface{}]int{"a": 1}, []int{1})
		assert.Nil(t, err)
		assert.False(t, ok)
	})
}
