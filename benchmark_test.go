package ratelimiter

import (
	"strconv"
	"testing"
	"time"
)

// Benchmarks deliberately use bounded keys and a deterministic clock. They
// measure accounting, not time.Now, HTTP, networking or cleanup scheduling.
func BenchmarkAlgorithms(b *testing.B) {
	for _, a := range algorithms {
		b.Run(string(a), func(b *testing.B) {
			for _, workload := range []string{"Accepted", "Rejected", "Parallel", "MultipleKeys", "NewUserBatch"} {
				b.Run(workload, func(b *testing.B) {
					now := time.Unix(0, 0)
					l := fixture(b, a, 128, func() time.Time { return now })
					keys := make([]string, 1024)
					for i := range keys {
						keys[i] = strconv.Itoa(i)
					}
					if workload == "Rejected" || workload == "Parallel" {
						for i := 0; i < 128; i++ {
							l.Allow(keys[0])
						}
					} else if workload != "NewUserBatch" {
						count := 1
						if workload == "MultipleKeys" {
							count = 64
						}
						for _, key := range keys[:count] {
							for i := 0; i < 128; i++ {
								l.Allow(key)
							}
						}
						now = now.Add(time.Hour)
					}
					b.ReportAllocs()
					b.ResetTimer()
					switch workload {
					case "Parallel":
						b.RunParallel(func(pb *testing.PB) {
							for pb.Next() {
								l.Allow(keys[0])
							}
						})
					case "Rejected":
						for i := 0; i < b.N; i++ {
							if l.Allow(keys[0]) {
								b.Fatal("accepted")
							}
						}
					case "Accepted", "MultipleKeys":
						count := 1
						if workload == "MultipleKeys" {
							count = 64
						}
						for i := 0; i < b.N; i++ {
							if i > 0 && i%(128*count) == 0 {
								now = now.Add(time.Hour)
							}
							if !l.Allow(keys[i%count]) {
								b.Fatal("rejected")
							}
						}
					case "NewUserBatch":
						for i := 0; i < b.N; i++ {
							// Cleanup is included once per 1024 admissions, amortized.
							if i > 0 && i%len(keys) == 0 {
								now = now.Add(time.Hour)
								sweep(l)
							}
							if !l.Allow(keys[i%len(keys)]) {
								b.Fatal("rejected")
							}
						}
					}
				})
			}
		})
	}
}

func BenchmarkTimeProgression(b *testing.B) {
	for _, a := range algorithms {
		b.Run(string(a), func(b *testing.B) {
			now := time.Unix(0, 0)
			l := fixture(b, a, 1, func() time.Time { return now })
			l.Allow("key")
			step := 20 * time.Second
			if a == AlgorithmTokenBucket || a == AlgorithmLeakyBucket {
				step = 500 * time.Millisecond
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				now = now.Add(step)
				if !l.Allow("key") {
					b.Fatal("time did not restore capacity")
				}
			}
		})
	}
}
