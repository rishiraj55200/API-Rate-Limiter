package main

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

func main() {
	url := "http://localhost:8080/api/data"
	numRequests := 25
	concurrency := 10

	var wg sync.WaitGroup
	requests := make(chan int, numRequests)

	// Result counters
	var successCount int
	var rateLimitedCount int
	var mu sync.Mutex

	fmt.Printf("Starting load test against %s\n", url)
	fmt.Printf("Sending %d requests with concurrency %d...\n\n", numRequests, concurrency)

	// Worker pool
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			client := &http.Client{Timeout: 5 * time.Second}
			for reqNum := range requests {
				req, _ := http.NewRequest("GET", url, nil)
				req.Header.Set("X-User-ID", "loadtest_user")

				resp, err := client.Do(req)
				if err != nil {
					fmt.Printf("Worker %d: Request %d failed: %v\n", workerID, reqNum, err)
					continue
				}

				mu.Lock()
				if resp.StatusCode == http.StatusOK {
					successCount++
				} else if resp.StatusCode == http.StatusTooManyRequests {
					rateLimitedCount++
				} else {
					fmt.Printf("Worker %d: Request %d returned unexpected status: %d\n", workerID, reqNum, resp.StatusCode)
				}
				mu.Unlock()
				resp.Body.Close()
			}
		}(i)
	}

	// Feed the workers
	for i := 0; i < numRequests; i++ {
		requests <- i
	}
	close(requests)
	wg.Wait()

	fmt.Println("--------------------------------------------------")
	fmt.Println("Load Test Results:")
	fmt.Printf("Total Requests Sent: %d\n", numRequests)
	fmt.Printf("Successful (200 OK): %d\n", successCount)
	fmt.Printf("Rate Limited (429):  %d\n", rateLimitedCount)
	fmt.Println("--------------------------------------------------")
	
	if successCount == 10 && rateLimitedCount == 15 {
		fmt.Println("SUCCESS: Rate limiter atomic counter worked perfectly!")
	} else {
		fmt.Println("NOTE: If limit was 10, but success count is not 10, atomicity might be broken, or algorithm behaves differently (e.g., token bucket initial burst).")
	}
}
