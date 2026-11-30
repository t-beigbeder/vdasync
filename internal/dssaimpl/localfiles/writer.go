package localfiles

import (
	"fmt"
	"io"
)

type lfLenWriter struct {
	ln      int64
	written int64
	wc      io.WriteCloser
}

// Write implements [io.WriteCloser].
func (l *lfLenWriter) Write(p []byte) (n int, err error) {
	n, err = l.wc.Write(p)
	if err != nil {
		return
	}
	l.written += int64(n)
	if l.ln >= 0 && l.written > l.ln {
		return n, fmt.Errorf("lfLenWriter: written %d > %d", l.written, l.ln)
	}
	return
}

// Close implements [io.WriteCloser].
func (l *lfLenWriter) Close() error {
	err := l.wc.Close()
	if err != nil {
		return err
	}
	if l.ln >= 0 && l.written != l.ln {
		return fmt.Errorf("lfLenWriter: written %d != %d", l.written, l.ln)
	}
	return nil
}

func makeLfLenWriter(ln int64, wc io.WriteCloser) io.WriteCloser {
	return &lfLenWriter{ln: ln, wc: wc}
}

var _ io.WriteCloser = &lfLenWriter{}
