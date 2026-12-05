package icapsftp

import (
	"io"
	"log/slog"
)

type icReader struct {
	lgr slog.Logger
	pr         *io.PipeReader
	err        error
	readIsDone chan error
}

// Read implements [io.ReadCloser].
func (ir *icReader) Read(p []byte) (n int, err error) {
	n, err = ir.pr.Read(p)
	ir.lgr.Debug("icReader.Read", "n", n, "err", err)
	return
}

// Close implements [io.ReadCloser].
func (ir *icReader) Close() error {
	err := ir.pr.Close()
	if ir.err == nil {
		ir.err = err
	}
	ir.lgr.Debug("icReader.Close: closing...", "err", ir.err)
	ir.readIsDone <- ir.err
	ir.lgr.Debug("icReader.Close: closed", "err", ir.err)
	return ir.err
}

var _ io.ReadCloser = &icReader{}

type icWriter struct {
	lgr slog.Logger
	pw         *io.PipeWriter
	readIsDone chan error
}

// Write implements [io.WriteCloser].
func (iw *icWriter) Write(p []byte) (n int, err error) {
	n, err = iw.pw.Write(p)
	iw.lgr.Debug("icWriter.Write", "n", n, "err", err)
	return
}

// Close implements [io.WriteCloser].
func (iw *icWriter) Close() error {
	err := iw.pw.Close()
	iw.lgr.Debug("icWriter.Close: closing...", "err", err)
	rErr := <-iw.readIsDone
	if err != nil {
		iw.lgr.Debug("icWriter.Close: closed", "err", err)
		return err
	}
	if rErr != nil {
		iw.lgr.Debug("icWriter.Close: closed", "rErr", rErr)
		return rErr
	}
	iw.lgr.Debug("icWriter.Close: closed", "err", "no!")
	return nil
}

var _ io.WriteCloser = &icWriter{}

func newIcWriter(lgr *slog.Logger) (*icReader, *icWriter) {
	readIsDone := make(chan error)
	iw := &icWriter{lgr: *lgr, readIsDone: readIsDone}
	ir := &icReader{lgr: *lgr, readIsDone: readIsDone}
	ir.pr, iw.pw = io.Pipe()
	return ir, iw
}
