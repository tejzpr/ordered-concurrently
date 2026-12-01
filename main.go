package orderedconcurrently

import (
	"container/heap"
	"context"
	"sync"
	"sync/atomic"
)

// Options options for Process
type Options struct {
	PoolSize         int
	OutChannelBuffer int
}

// OrderedOutput is the output channel type from Process
type OrderedOutput struct {
	Value     interface{}
	Remaining func() int
}

// WorkFunction interface
type WorkFunction interface {
	Run(ctx context.Context) interface{}
}

// Process processes work function based on input.
// It Accepts an WorkFunction read channel, work function and concurrent go routine pool size.
// It Returns an interface{} channel.
// If ctx is cancelled, undelivered results are dropped and the channel is closed.
func Process(ctx context.Context, inputChan <-chan WorkFunction, options *Options) <-chan OrderedOutput {
	poolSize, outChannelBuffer := 1, 0
	if options != nil {
		if options.PoolSize > 1 {
			poolSize = options.PoolSize
		}
		if options.OutChannelBuffer > 0 {
			outChannelBuffer = options.OutChannelBuffer
		}
	}
	outputChan := make(chan OrderedOutput, outChannelBuffer)
	processChan := make(chan *processInput, poolSize)
	aggregatorChan := make(chan *processInput, poolSize)
	// inFlight bounds the number of items that have been accepted from
	// inputChan but not yet emitted on outputChan. A slot is acquired before
	// an item is dispatched to the pool and released once it is sent to
	// outputChan. This provides back pressure: a slow item at the head of the
	// queue stops new input from being consumed once the window is full,
	// rather than letting completed items accumulate in the heap unbounded.
	inFlight := make(chan struct{}, poolSize)

	// Go routine to print data in order
	go func() {
		var current uint64
		// buffered mirrors outputHeap.Len() so Remaining can be called from
		// the consumer's goroutine.
		var buffered int32
		outputHeap := &processInputHeap{}
		defer func() {
			close(outputChan)
		}()
		remaining := func() int {
			return int(atomic.LoadInt32(&buffered))
		}
		for item := range aggregatorChan {
			heap.Push(outputHeap, item)
			atomic.StoreInt32(&buffered, int32(outputHeap.Len()))
			for {
				if top, ok := outputHeap.Peek(); !ok || top.order != current {
					break
				}
				value := heap.Pop(outputHeap).(*processInput).value
				atomic.StoreInt32(&buffered, int32(outputHeap.Len()))
				select {
				case outputChan <- OrderedOutput{Value: value, Remaining: remaining}:
				case <-ctx.Done():
					return
				}
				<-inFlight
				current++
			}
		}
	}()

	poolWg := sync.WaitGroup{}
	poolWg.Add(poolSize)
	// Create a goroutine pool
	for i := 0; i < poolSize; i++ {
		go func(worker int) {
			defer func() {
				poolWg.Done()
			}()
			for input := range processChan {
				input.value = input.workFn.Run(ctx)
				input.workFn = nil
				select {
				case aggregatorChan <- input:
				case <-ctx.Done():
					return
				}
			}
		}(i)
	}

	go func() {
		poolWg.Wait()
		close(aggregatorChan)
	}()

	go func() {
		defer func() {
			close(processChan)
		}()
		var order uint64
		for {
			var input WorkFunction
			var ok bool
			select {
			case input, ok = <-inputChan:
			case <-ctx.Done():
				return
			}
			if !ok {
				return
			}
			select {
			case inFlight <- struct{}{}:
			case <-ctx.Done():
				return
			}
			select {
			case processChan <- &processInput{workFn: input, order: order}:
			case <-ctx.Done():
				return
			}
			order++
		}
	}()
	return outputChan
}
