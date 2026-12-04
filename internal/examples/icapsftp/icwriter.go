package icapsftp

import "io"

type icReader struct {
	pr         *io.PipeReader
	err        error
	readIsDone chan error
}

// Read implements [io.ReadCloser].
func (ir *icReader) Read(p []byte) (n int, err error) {
	n, err = ir.pr.Read(p)
	return
}

// Close implements [io.ReadCloser].
func (ir *icReader) Close() error {
	if ir.err == nil {
		ir.err = ir.pr.Close()
	} else {
		ir.pr.CloseWithError(ir.err)
	}
	ir.readIsDone <- ir.err
	return ir.err
}

var _ io.ReadCloser = &icReader{}

type icWriter struct {
	pw         *io.PipeWriter
	readIsDone chan error
}

// Write implements [io.WriteCloser].
func (iw *icWriter) Write(p []byte) (n int, err error) {
	n, err = iw.pw.Write(p)
	return
}

// Close implements [io.WriteCloser].
func (iw *icWriter) Close() error {
	err := iw.pw.Close()
	rErr := <-iw.readIsDone
	if err != nil {
		return err
	}
	if rErr != nil {
		return rErr
	}
	return nil
}

var _ io.WriteCloser = &icWriter{}

func newIcWriter() (*icReader, *icWriter) {
	readIsDone := make(chan error)
	iw := &icWriter{readIsDone: readIsDone}
	ir := &icReader{readIsDone: readIsDone}
	ir.pr, iw.pw = io.Pipe()
	return ir, iw
}
