package random

import (
	"crypto/rand"
	"math/big"
	"strconv"

	"github.com/treeyh/soc-go-common/core/utils/times"
	"github.com/treeyh/soc-go-common/core/utils/uuid"
)

const defaultRandomAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

func Token() string {
	return uuid.NewUuid()
}

func RandomString2(count int) string {
	return RandomString(count, []byte(defaultRandomAlphabet))
}

func RandomString(count int, source []byte) string {
	if count <= 0 || len(source) == 0 {
		return ""
	}
	result := make([]byte, count)
	max := big.NewInt(int64(len(source)))
	for i := 0; i < count; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic(err)
		}
		result[i] = source[n.Int64()]
	}
	return string(result)
}

func RandomFileName() string {
	return uuid.NewUuid() + strconv.FormatInt(times.GetNowMillisecond(), 10)
}
