// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Test input for the go4mini VM: goroutines, channels, select, sync and sleeping.
package main

import (
	"fmt"
	"sync"
	"time"
)

func producer(n int, out chan<- int) {
	for i := 0; i < n; i++ {
		out <- i
	}
	close(out)
}

func main() {
	var wg sync.WaitGroup
	results := make(chan int, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results <- i * i
		}(i)
	}
	wg.Wait()
	close(results)
	sum := 0
	for v := range results {
		sum += v
	}
	fmt.Println("sum of squares:", sum)

	ch := make(chan int)
	go producer(50, ch)
	total := 0
	for v := range ch {
		total += v
	}
	fmt.Println("unbuffered total:", total)

	var mu sync.Mutex
	counter := 0
	var wg2 sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			for j := 0; j < 100; j++ {
				mu.Lock()
				counter++
				mu.Unlock()
			}
		}()
	}
	wg2.Wait()
	fmt.Println("counter:", counter)

	timeout := time.After(20 * time.Millisecond)
	tick := make(chan struct{})
	go func() {
		time.Sleep(5 * time.Millisecond)
		close(tick)
	}()
	got := []string{}
	for len(got) < 2 {
		select {
		case <-tick:
			got = append(got, "tick")
			tick = nil
		case <-timeout:
			got = append(got, "timeout")
		}
	}
	fmt.Println(got)
}
