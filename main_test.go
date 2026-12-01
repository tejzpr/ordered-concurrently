package orderedconcurrently

import (
	"context"
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type zeroLoadWorker int

func (w zeroLoadWorker) Run(ctx context.Context) interface{} {
	return w * 2
}

type loadWorker int

func (w loadWorker) Run(ctx context.Context) interface{} {
	time.Sleep(time.Millisecond * time.Duration(rand.Intn(100)))
	return w * 2
}

func Test1(t *testing.T) {
	t.Run("Test with Preset Pool Size", func(t *testing.T) {
		ctx := context.Background()
		max := 10
		inputChan := make(chan WorkFunction)
		wg := &sync.WaitGroup{}

		outChan := Process(ctx, inputChan, &Options{PoolSize: 10})
		counter := 0
		go func(t *testing.T) {
			for out := range outChan {
				if _, ok := out.Value.(loadWorker); !ok {
					t.Error("Invalid output")
				} else {
					counter++
				}
				wg.Done()
			}
		}(t)

		// Create work and the associated order
		for work := 0; work < max; work++ {
			wg.Add(1)
			inputChan <- loadWorker(work)
		}
		close(inputChan)
		wg.Wait()
		if counter != max {
			t.Error("Input count does not match output count")
		}
		t.Log("Test with Preset Pool Size Completed")
	})
}

func Test2(t *testing.T) {
	t.Run("Test with default Pool Size", func(t *testing.T) {
		ctx := context.Background()

		max := 10
		inputChan := make(chan WorkFunction)
		wg := &sync.WaitGroup{}

		outChan := Process(ctx, inputChan, &Options{OutChannelBuffer: 2})
		counter := 0
		go func(t *testing.T) {
			for out := range outChan {
				if _, ok := out.Value.(loadWorker); !ok {
					t.Error("Invalid output")
				} else {
					counter++
				}
				wg.Done()
			}
		}(t)

		// Create work and the associated order
		for work := 0; work < max; work++ {
			wg.Add(1)
			inputChan <- loadWorker(work)
		}
		close(inputChan)
		wg.Wait()
		if counter != max {
			t.Error("Input count does not match output count")
		}
		t.Log("Test with Default Pool Size Completed")
	})
}

func Test3(t *testing.T) {
	t.Run("Test Zero Load", func(t *testing.T) {
		ctx := context.Background()

		max := 10
		inputChan := make(chan WorkFunction)
		wg := &sync.WaitGroup{}

		outChan := Process(ctx, inputChan, &Options{OutChannelBuffer: 2})
		counter := 0
		go func(t *testing.T) {
			for out := range outChan {
				if _, ok := out.Value.(zeroLoadWorker); !ok {
					t.Error("Invalid output")
				} else {
					counter++
				}
				wg.Done()
			}
		}(t)

		// Create work and the associated order
		for work := 0; work < max; work++ {
			wg.Add(1)
			inputChan <- zeroLoadWorker(work)
		}
		close(inputChan)
		wg.Wait()
		if counter != max {
			t.Error("Input count does not match output count")
		}
		t.Log("Test with Default Pool Size and Zero Load Completed")
	})

}

func Test4(t *testing.T) {
	t.Run("Test without workgroup", func(t *testing.T) {
		ctx := context.Background()

		max := 10
		inputChan := make(chan WorkFunction)
		output := Process(ctx, inputChan, &Options{PoolSize: 10, OutChannelBuffer: 10})
		go func() {
			for work := 0; work < max; work++ {
				inputChan <- zeroLoadWorker(work)
			}
			close(inputChan)
		}()
		counter := 0
		for out := range output {
			if _, ok := out.Value.(zeroLoadWorker); !ok {
				t.Error("Invalid output")
			} else {
				counter++
			}
		}
		if counter != max {
			t.Error("Input count does not match output count")
		}
		t.Log("Test without workgroup Completed")
	})
}

func TestSortedData(t *testing.T) {
	t.Run("Test if response is sorted", func(t *testing.T) {
		ctx := context.Background()

		max := 10
		inputChan := make(chan WorkFunction)
		output := Process(ctx, inputChan, &Options{PoolSize: 10, OutChannelBuffer: 10})
		go func() {
			for work := 0; work < max; work++ {
				inputChan <- loadWorker(work)
			}
			close(inputChan)
		}()
		var res []loadWorker
		for out := range output {
			res = append(res, out.Value.(loadWorker))
		}
		if len(res) != max {
			t.Errorf("unexpected output count %d", len(res))
		}
		for i, v := range res {
			if int(v) != i*2 {
				t.Errorf("output %d: expected %d, got %d", i, i*2, v)
			}
		}
		t.Log("Test if response is sorted")
	})
}

func TestSortedDataMultiple(t *testing.T) {
	for i := 0; i < 50; i++ {
		t.Run("Test if response is sorted", func(t *testing.T) {
			ctx := context.Background()

			max := 10
			inputChan := make(chan WorkFunction)
			output := Process(ctx, inputChan, &Options{PoolSize: 10, OutChannelBuffer: 10})
			go func() {
				for work := 0; work < max; work++ {
					inputChan <- loadWorker(work)
				}
				close(inputChan)
			}()
			var res []loadWorker
			for out := range output {
				res = append(res, out.Value.(loadWorker))
			}
			if len(res) != max {
				t.Errorf("unexpected output count %d", len(res))
			}
			for i, v := range res {
				if int(v) != i*2 {
					t.Errorf("output %d: expected %d, got %d", i, i*2, v)
				}
			}
			t.Log("Test if response is sorted")
		})
	}
}

func TestStreamingInput(t *testing.T) {
	t.Run("Test streaming input", func(t *testing.T) {
		ctx := context.Background()
		inputChan := make(chan WorkFunction, 10)
		output := Process(ctx, inputChan, &Options{PoolSize: 10, OutChannelBuffer: 10})

		ticker := time.NewTicker(100 * time.Millisecond)
		done := make(chan bool)
		wg := &sync.WaitGroup{}
		go func() {
			input := 0
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					wg.Add(1)
					inputChan <- zeroLoadWorker(input)
					input++
				}
			}
		}()

		var res []zeroLoadWorker

		go func() {
			for out := range output {
				res = append(res, out.Value.(zeroLoadWorker))
				wg.Done()
			}
		}()

		time.Sleep(1600 * time.Millisecond)
		ticker.Stop()
		done <- true
		close(inputChan)
		wg.Wait()
		if len(res) == 0 {
			t.Errorf("unexpected output count %d", len(res))
		}
		for i, v := range res {
			if int(v) != i*2 {
				t.Errorf("output %d: expected %d, got %d", i, i*2, v)
			}
		}
		t.Log("Test streaming input")
	})
}

type blockingWorker struct {
	id      int
	release <-chan struct{}
}

func (w blockingWorker) Run(ctx context.Context) interface{} {
	if w.release != nil {
		<-w.release
	}
	return w.id
}

func TestBackPressure(t *testing.T) {
	ctx := context.Background()
	poolSize := 10
	total := 1000
	inputChan := make(chan WorkFunction)
	output := Process(ctx, inputChan, &Options{PoolSize: poolSize, OutChannelBuffer: 10})

	release := make(chan struct{})
	var accepted int64
	go func() {
		for i := 0; i < total; i++ {
			w := blockingWorker{id: i}
			if i == 0 {
				// The head of the queue blocks until released.
				w.release = release
			}
			inputChan <- w
			atomic.AddInt64(&accepted, 1)
		}
		close(inputChan)
	}()

	// Give the producer ample time to push as much as Process will accept.
	time.Sleep(200 * time.Millisecond)
	// At most poolSize items may be in flight, plus one held by the dispatcher
	// while it waits for a free slot.
	if got := atomic.LoadInt64(&accepted); got > int64(poolSize+1) {
		t.Fatalf("expected back pressure to limit accepted inputs to %d, got %d", poolSize+1, got)
	}

	close(release)
	expected := 0
	for out := range output {
		if out.Value.(int) != expected {
			t.Fatalf("expected %d, got %d", expected, out.Value)
		}
		expected++
	}
	if expected != total {
		t.Fatalf("expected %d outputs, got %d", total, expected)
	}
}

func benchmarkProcess(max int, work func(int) WorkFunction) {
	inputChan := make(chan WorkFunction)
	output := Process(context.Background(), inputChan, &Options{PoolSize: 10, OutChannelBuffer: 10})
	go func() {
		for i := 0; i < max; i++ {
			inputChan <- work(i)
		}
		close(inputChan)
	}()
	for out := range output {
		_ = out
	}
}

func BenchmarkOC(b *testing.B) {
	benchmarkProcess(b.N, func(i int) WorkFunction { return zeroLoadWorker(i) })
}

func BenchmarkOCLoad(b *testing.B) {
	benchmarkProcess(b.N, func(i int) WorkFunction { return loadWorker(i) })
}

func BenchmarkOC2(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchmarkProcess(1000, func(i int) WorkFunction { return zeroLoadWorker(i) })
	}
}

func TestContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	inputChan := make(chan WorkFunction)
	output := Process(ctx, inputChan, nil)
	go func() {
		for i := 0; ; i++ {
			select {
			case inputChan <- zeroLoadWorker(i):
			case <-ctx.Done():
				return
			}
		}
	}()
	out := <-output
	_ = out.Remaining()
	cancel()
	// The output channel must close even though input is never closed.
	timeout := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-output:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("output channel not closed after context cancel")
		}
	}
}
