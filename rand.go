package mybase

import (
	"math"
	"sync"
	"time"
)

const minstdMod uint64 = 0x7FFFFFFF // 2147483647

func normalizeSeed(seed int64) uint64 {
	var u uint64
	if seed < 0 {
		if seed == math.MinInt64 {
			u = uint64(seed)
		} else {
			u = uint64(-seed)
		}
	} else {
		u = uint64(seed)
	}
	s := u % minstdMod
	if s == 0 {
		s = 1
	}
	return s
}

type MyRand struct {
	mutex sync.Mutex
	seed  uint64
}

func (m *MyRand) Seed(seed int64) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.seed = normalizeSeed(seed)
}

func (m *MyRand) next31Locked() int32 {
	if m.seed == 0 || m.seed >= minstdMod {
		m.seed = normalizeSeed(int64(m.seed))
	}
	m.seed = (48271 * m.seed + 1) % minstdMod
	return int32(m.seed)
}

func (m *MyRand) int31() int32 {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return m.next31Locked()
}

func (m *MyRand) Float64() float64 {
again:
	f := float64(m.int31()) / float64(minstdMod)
	if f == 1 {
		goto again // resample; this branch is taken O(never)
	}
	return f
}

func (m *MyRand) Int63() int64 {
	m.mutex.Lock()
	a := m.next31Locked()
	b := m.next31Locked()
	c := m.next31Locked()
	m.mutex.Unlock()
	return ((int64(a) << 32) | (int64(b) << 1) | int64(c&1)) & 0x7FFFFFFFFFFFFFFF
}

func (m *MyRand) Intn(n int) int {
	if n <= 0 {
		panic("invalid argument to Intn")
	}
	if n <= math.MaxInt32 {
		return int(m.Int31(int32(n)))
	}
	return int(m.Int63() % int64(n))
}

// 100w及以上的n建议使用Int63()
func (m *MyRand) Int31(n int32) int32 {
	if n <= 0 {
		panic("invalid argument to Int31")
	}
	return m.int31() % n
}

func (m *MyRand) Float32() float32 {
again:
	f := float32(m.Float64())
	if f == 1 {
		goto again // resample; this branch is taken O(very rarely)
	}
	return f
}

func NewMyRand() *MyRand {
	return &MyRand{seed: normalizeSeed(time.Now().UnixNano())}
}
