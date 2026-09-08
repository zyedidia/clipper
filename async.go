package clipper

// GetClipboardAsync starts detecting a clipboard and returns without waiting.
// Candidates are initialized in order, just as with GetClipboard. The returned
// clipboard's Init, ReadAll, and WriteAll methods wait for detection and return
// its error if no candidate works. Init can be called again to wait for the same
// result; it does not reinitialize the selected backend.
//
// The candidate slice is copied. Callers must not initialize or use the candidate
// objects separately while detection is running. Concurrent reads and writes
// still require a backend that supports them.
func GetClipboardAsync(clips ...Clipboard) Clipboard {
	clips = append([]Clipboard(nil), clips...)
	c := &asyncClipboard{done: make(chan struct{})}
	go func() {
		c.clipboard, c.err = GetClipboard(clips...)
		close(c.done)
	}()
	return c
}

type asyncClipboard struct {
	done      chan struct{}
	clipboard Clipboard
	err       error
}

func (c *asyncClipboard) Init() error {
	<-c.done
	return c.err
}

func (c *asyncClipboard) ReadAll(reg string) ([]byte, error) {
	if err := c.Init(); err != nil {
		return nil, err
	}
	return c.clipboard.ReadAll(reg)
}

func (c *asyncClipboard) WriteAll(reg string, p []byte) error {
	if err := c.Init(); err != nil {
		return err
	}
	return c.clipboard.WriteAll(reg, p)
}
