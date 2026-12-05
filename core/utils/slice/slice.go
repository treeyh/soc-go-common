package slice

import (
	"reflect"
	"strings"

	"github.com/treeyh/soc-go-common/core/errors"
)

// SliceUniqueString 通过map保序去重slice
func SliceUniqueString(s []string) []string {
	size := len(s)
	if size == 0 {
		return []string{}
	}

	seen := make(map[string]struct{}, size)
	ret := make([]string, 0, size)
	for _, v := range s {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		ret = append(ret, v)
	}
	return ret
}

// SliceUniqueInt64 通过map保序去重slice
func SliceUniqueInt64(s []int64) []int64 {
	size := len(s)
	if size == 0 {
		return []int64{}
	}

	seen := make(map[int64]struct{}, size)
	ret := make([]int64, 0, size)
	for _, v := range s {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		ret = append(ret, v)
	}
	return ret
}

// EqualString 判断string是否存在数组中
func EqualString(v string, sl []string) bool {
	for _, vv := range sl {
		if vv == v {
			return true
		}
	}
	return false
}

// ContainString 判断string是否包含在数组的string中
func ContainString(v string, sl []string) bool {
	for _, vv := range sl {
		if strings.Contains(v, vv) {
			return true
		}
	}
	return false
}

// HasPrefixString 判断string是否包含在前缀数组的string中
func HasPrefixString(v string, sl []string) bool {
	for _, vv := range sl {
		if strings.HasPrefix(v, vv) {
			return true
		}
	}
	return false
}

func safeEqual(a, b interface{}) bool {
	if a == nil || b == nil {
		return a == b
	}
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	if va.Comparable() && vb.Comparable() {
		return a == b
	}
	return reflect.DeepEqual(a, b)
}

// ContainIface 判断对象是否存在数组中
func ContainIface(v interface{}, sl []interface{}) bool {
	for _, vv := range sl {
		if safeEqual(vv, v) {
			return true
		}
	}
	return false
}

// Contain 判断对象是否包含在数组的string中
func Contain(list interface{}, obj interface{}) (bool, errors.AppError) {
	if list == nil {
		return false, errors.NewAppError(errors.ObjectNotArray)
	}
	targetValue := reflect.ValueOf(list)
	switch targetValue.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < targetValue.Len(); i++ {
			if safeEqual(targetValue.Index(i).Interface(), obj) {
				return true, nil
			}
		}
		return false, nil
	case reflect.Map:
		keyVal := reflect.ValueOf(obj)
		if !keyVal.IsValid() || !keyVal.Comparable() || !keyVal.Type().AssignableTo(targetValue.Type().Key()) {
			return false, nil
		}
		if targetValue.MapIndex(keyVal).IsValid() {
			return true, nil
		}
		return false, nil
	}
	return false, errors.NewAppError(errors.ObjectNotArray)

}

// ToSlice 对象转list
func ToSlice(arr interface{}) []interface{} {
	v := reflect.ValueOf(arr)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		panic("toslice arr not slice")
	}
	l := v.Len()
	ret := make([]interface{}, l)
	for i := 0; i < l; i++ {
		ret[i] = v.Index(i).Interface()
	}
	return ret
}
