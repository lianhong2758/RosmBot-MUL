package rosm

import (
	"sync"
	"testing"
	"time"
)

func TestNextOrder(t *testing.T) {
	ctx := new(Ctx)
	kind := t.Name()
	first, cancel := ctx.GetNext(kind, false)
	defer cancel()
	second, stop := ctx.GetNext(kind, true)
	defer stop()
	third, cleanup := ctx.GetNext(kind, true)
	defer cleanup()
	if ctx.sendNext(kind+"other") || !ctx.sendNext(kind) {
		t.Fatal("unexpected block status")
	}
	for _, ch := range []chan *Ctx{first, second} {
		if <-ch != ctx {
			t.Fatal("wrong event")
		}
		if _, ok := <-ch; ok {
			t.Fatal("expected closed channel")
		}
	}
	other := new(Ctx)
	if !other.sendNext(kind) || <-third != other || ctx.sendNext(kind) {
		t.Fatal("incorrect registration order or cleanup")
	}
}

func TestNextCancelDuringRule(t *testing.T) {
	ctx := new(Ctx)
	var stop func()
	var ch chan *Ctx
	ch, stop = ctx.GetNext(t.Name(), true, func(*Ctx) bool { stop(); return true })
	if ctx.sendNext(t.Name()) {
		t.Fatal("cancelled waiter blocked event")
	}
	stop()
	if _, ok := <-ch; ok {
		t.Fatal("cancelled waiter received event")
	}
}

func TestNextConcurrent(t *testing.T) {
	ctx := new(Ctx)
	kind := t.Name()
	var wg sync.WaitGroup
	for range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch, stop := ctx.GetNext(kind, false)
			done := make(chan struct{})
			go func() { ctx.sendNext(kind); close(done) }()
			stop()
			<-done
			if got, ok := <-ch; ok && got != ctx {
				t.Error("wrong event")
			}
			if _, ok := <-ch; ok {
				t.Error("duplicate delivery")
			}
		}()
	}
	wg.Wait()
	Default.next.RLock()
	defer Default.next.RUnlock()
	if _, ok := Default.next.byType[kind]; ok {
		t.Fatal("leaked waiters")
	}
}

func TestNextTimeout(t *testing.T) {
	ctx := new(Ctx)
	func() {
		ch, stop := ctx.GetNext(t.Name(), true, func(c *Ctx) bool { return c == ctx })
		defer stop()
		if new(Ctx).sendNext(t.Name()) {
			t.Fatal("rule mismatch blocked event")
		}
		select {
		case <-ch:
			t.Fatal("unexpected event")
		case <-time.After(time.Millisecond):
		}
	}()
	if ctx.sendNext(t.Name()) {
		t.Fatal("expired waiter blocked event")
	}
}
