package encrypted

import (
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/t-beigbeder/vdasync/internal/common"
)

type closeCbType func(int64, error)

type eWriterImpl struct {
	lgr      *slog.Logger
	tw       io.WriteCloser
	ln       int64
	aw       io.WriteCloser
	nWritten int64
	closeCb  closeCbType
	closed   bool
}

// Close implements [io.WriteCloser].
func (e *eWriterImpl) Close() error {
	if e.closed {
		e.lgr.Debug("eWriterImpl.Close: already closed")
		return errors.New("eWriterImpl.Close: already closed")
	}
	e.closed = true
	err := e.aw.Close()
	if err == nil {
		if e.ln >= 0 && e.nWritten > e.ln {
			err = fmt.Errorf("eWriterImpl.Close: written %d > %d", e.nWritten, e.ln)
		}
	}
	if e.closeCb != nil {
		e.closeCb(e.nWritten, err)
	}
	e.aw = nil
	tcErr := e.tw.Close()
	if tcErr != nil {
		e.lgr.Debug("eWriterImpl.Close", "err", tcErr)
	}
	e.closeCb = nil
	return err
}

// Write implements [io.WriteCloser].
func (e *eWriterImpl) Write(p []byte) (int, error) {
	n, err := e.aw.Write(p)
	if err != nil {
		return n, err
	}
	e.nWritten += int64(n)
	if e.ln >= 0 && e.nWritten > e.ln {
		return n, fmt.Errorf("eWriterImpl: written %d > %d", e.nWritten, e.ln)
	}
	return n, nil
}

func makeEWriter(
	lgr *slog.Logger, tw io.WriteCloser, ln int64, cb closeCbType, ageRecipients ...string,
) (io.WriteCloser, error) {
	aw, err := common.AgeEncrypt(tw, ageRecipients...)
	if err != nil {
		return nil, err
	}
	return &eWriterImpl{lgr: lgr, tw: tw, ln: ln, aw: aw, closeCb: cb}, nil
}
