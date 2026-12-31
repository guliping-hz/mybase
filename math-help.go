package mybase

import (
	"crypto/rand"
	"math"
	"math/big"
	"time"
)

// maxValue > 0
func GetRandom(maxValue int) int {
	if maxValue <= 0 {
		return 0
	}
	return RandInt(0, maxValue)
}

func GetRandomI32(maxValue int) int32 {
	return int32(GetRandom(maxValue))
}

// 区间：[minValue,maxValue)
func RandInt(minValue, maxValue int) int {
	if maxValue <= minValue {
		return minValue
	}
	diff := maxValue - minValue
	ret, err := rand.Int(rand.Reader, big.NewInt(int64(diff)))
	if err != nil {
		return minValue
	}
	return int(ret.Int64()) + minValue
}

func GetRandSeed() int64 {
	n, err := rand.Int(rand.Reader, big.NewInt(math.MaxInt64))
	if err != nil {
		return time.Now().UnixNano()
	}
	return n.Int64()
}
