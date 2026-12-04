package icapsftp

import "io"

type icWriter struct {
	pr *io.PipeReader
	pw *io.PipeWriter
}

// Write implements [io.WriteCloser].
func (iw *icWriter) Write(p []byte) (n int, err error) {
	n, err = iw.pw.Write(p)
	return
}

// Close implements [io.WriteCloser].
func (iw *icWriter) Close() error {
	err := iw.pw.Close()
	return err
}

var _ io.WriteCloser = &icWriter{}

func newIcWriter(ln int64) *icWriter {
	iw := &icWriter{}
	iw.pr, iw.pw = io.Pipe()
	return iw
}
