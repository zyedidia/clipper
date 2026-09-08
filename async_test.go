package clipper

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// gatedClipboard models a slow external probe, using the real in-memory
// backend for reads and writes after initialization.
type gatedClipboard struct {
	Internal
	started chan struct{}
	release chan struct{}
	once    sync.Once
	err     error
	text    string
}

func newGatedClipboard(t *testing.T, text string, err error) *gatedClipboard {
	t.Helper()
	c := &gatedClipboard{
		started: make(chan struct{}), release: make(chan struct{}),
		text: text, err: err,
	}
	t.Cleanup(c.finish)
	return c
}

func (c *gatedClipboard) finish() { c.once.Do(func() { close(c.release) }) }

func (c *gatedClipboard) Init() error {
	close(c.started)
	<-c.release
	if c.err != nil {
		return c.err
	}
	if err := c.Internal.Init(); err != nil {
		return err
	}
	return c.Internal.WriteAll(RegClipboard, []byte(c.text))
}

func startAsync(t *testing.T, clips ...Clipboard) Clipboard {
	t.Helper()
	result := make(chan Clipboard, 1)
	go func() { result <- GetClipboardAsync(clips...) }()
	select {
	case c := <-result:
		return c
	case <-time.After(5 * time.Second):
		t.Fatal("GetClipboardAsync waited for clipboard detection")
		return nil
	}
}

func waitStarted(t *testing.T, c *gatedClipboard) {
	t.Helper()
	select {
	case <-c.started:
	case <-time.After(5 * time.Second):
		t.Fatal("clipboard detection did not start")
	}
}

func TestGetClipboardAsyncWaitsBeforeUse(t *testing.T) {
	for _, operation := range []string{"init", "read", "write"} {
		t.Run(operation, func(t *testing.T) {
			backend := newGatedClipboard(t, "original", nil)
			c := startAsync(t, backend)
			waitStarted(t, backend)
			done := make(chan error, 1)
			go func() {
				switch operation {
				case "init":
					done <- c.Init()
				case "read":
					p, err := c.ReadAll(RegClipboard)
					if err == nil && string(p) != "original" {
						err = errors.New("read did not return the initialized clipboard")
					}
					done <- err
				case "write":
					done <- c.WriteAll(RegClipboard, []byte("updated"))
				}
			}()
			select {
			case err := <-done:
				t.Fatalf("%s completed before detection: %v", operation, err)
			case <-time.After(20 * time.Millisecond):
			}
			backend.finish()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("operation did not finish after detection")
			}
			want := "original"
			if operation == "write" {
				want = "updated"
			}
			p, err := c.ReadAll(RegClipboard)
			if err != nil || string(p) != want {
				t.Fatalf("ReadAll = %q, %v; want %q", p, err, want)
			}
			// Waiting again must not initialize the backend twice or erase a write.
			if err := c.Init(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGetClipboardAsyncPreservesCandidateOrder(t *testing.T) {
	first := newGatedClipboard(t, "", errors.New("unavailable"))
	second := newGatedClipboard(t, "second", nil)
	last := newGatedClipboard(t, "last", nil)
	second.finish()
	last.finish()
	clips := []Clipboard{first, second, last}
	c := startAsync(t, clips...)
	waitStarted(t, first)
	// The caller may reuse its slice once the constructor has returned.
	clips[1] = last
	select {
	case <-second.started:
		t.Fatal("a later candidate was probed before the first finished")
	default:
	}
	first.finish()
	p, err := c.ReadAll(RegClipboard)
	if err != nil || string(p) != "second" {
		t.Fatalf("ReadAll = %q, %v; want second", p, err)
	}
	select {
	case <-last.started:
		t.Fatal("probed a lower-priority backend after finding a usable clipboard")
	default:
	}
}

func TestGetClipboardAsyncReportsDetectionErrors(t *testing.T) {
	firstErr, secondErr := errors.New("first"), errors.New("second")
	first := newGatedClipboard(t, "", firstErr)
	second := newGatedClipboard(t, "", secondErr)
	first.finish()
	second.finish()
	c := startAsync(t, first, second)
	_, readErr := c.ReadAll(RegClipboard)
	for _, err := range []error{c.Init(), readErr, c.WriteAll(RegClipboard, []byte("text"))} {
		errs, ok := err.(MultiErr)
		if !ok || len(errs) != 2 || errs[0] != firstErr || errs[1] != secondErr {
			t.Fatalf("detection error = %#v; want both errors in candidate order", err)
		}
	}
	if err := GetClipboardAsync().Init(); err == nil {
		t.Fatal("an empty candidate list should fail detection")
	}
}

func TestGetClipboardAsyncForwardsRegistersAndErrors(t *testing.T) {
	c := GetClipboardAsync(&Internal{})
	for _, reg := range []string{RegClipboard, RegPrimary} {
		if err := c.WriteAll(reg, []byte(reg)); err != nil {
			t.Fatal(err)
		}
		p, err := c.ReadAll(reg)
		if err != nil || string(p) != reg {
			t.Fatalf("ReadAll(%q) = %q, %v", reg, p, err)
		}
	}
	_, err := c.ReadAll("missing")
	var invalid *ErrInvalidReg
	if !errors.As(err, &invalid) || invalid.Reg != "missing" {
		t.Fatalf("ReadAll returned %v; want ErrInvalidReg", err)
	}
}

func TestGetClipboardAsyncConcurrentWaiters(t *testing.T) {
	backend := newGatedClipboard(t, "ready", nil)
	c := startAsync(t, backend)
	waitStarted(t, backend)
	var waiters sync.WaitGroup
	for i := 0; i < 20; i++ {
		waiters.Add(1)
		go func() {
			defer waiters.Done()
			p, err := c.ReadAll(RegClipboard)
			if err != nil || string(p) != "ready" {
				t.Errorf("ReadAll = %q, %v; want ready", p, err)
			}
		}()
	}
	backend.finish()
	waiters.Wait()
}
