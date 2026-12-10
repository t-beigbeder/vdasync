package icapsftp

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"

	"github.com/t-beigbeder/vdasync/dssa"
	"github.com/t-beigbeder/vdasync/internal/common"
)

type pWriterImpl struct {
	lgr        *slog.Logger
	underlying dssa.Dssa
	ic         VdaIcapClient
	opts       *IcapSftpOptions
	path_      string
	ln         int64
	closed     bool
	icapDone   bool
	icw        io.WriteCloser
	icErrFound bool
	cPath      string
	efw        io.WriteCloser
}

var _ io.WriteCloser = &pWriterImpl{}

// Close implements [io.WriteCloser].
func (p *pWriterImpl) Close() (err error) {
	if p.closed {
		err = errors.New("pWriterImpl: already closed")
		return
	}
	if p.icapDone {
		err = errors.New("pWriterImpl: close on icap done stream")
		return
	}

	defer func() {
		p.icapDone = true
		if err == nil {
			return
		}
		if p.efw != nil {
			p.efw.Close()
		}
		if p.icw != nil {
			p.icw.Close()
		}
		if p.cPath != "" {
			os.Remove(p.cPath)
		}
	}()

	err = p.icw.Close()
	if err != nil {
		p.icErrFound = true
		return
	}
	p.icw = nil
	err = p.efw.Close()
	if err != nil {
		return
	}
	p.efw = nil

	dss := p.underlying
	var (
		cfr io.ReadCloser
		efr io.Reader
		twc io.WriteCloser
		ln  int64
	)
	if cfr, err = os.Open(p.cPath); err != nil {
		return
	}
	defer cfr.Close()
	if efr, err = common.AgeDecrypt(cfr, p.ic.GetAgeId()); err != nil {
		return
	}
	if twc, err = dss.GetLenWriteCloser(p.path_, p.ln); err != nil {
		return
	}
	defer twc.Close()
	if ln, err = io.Copy(twc, efr); err != nil {
		return
	}
	if ln != p.ln {
		err = fmt.Errorf("pWriterImpl: close: cached length %d differs from source %d", ln, p.ln)
		return
	}
	return
}

// Write implements [io.WriteCloser].
func (p *pWriterImpl) Write(buf []byte) (n int, err error) {
	if p.closed {
		return 0, errors.New("pWriterImpl: write on closed stream")
	}
	if p.icapDone {
		return 0, errors.New("pWriterImpl: write on icap done stream")
	}
	defer func() {
		if err == nil {
			return
		}
		if p.efw != nil {
			p.efw.Close()
		}
		if p.cPath != "" {
			os.Remove(p.cPath)
		}
		if p.icw != nil {
			p.icw.Close()
		}
		p.icapDone = true
	}()

	if p.icw == nil {
		if p.icw, err = p.ic.GetLenWriteCloser(p.path_, p.ln); err != nil {
			return
		}
		var (
			id  string
			cfw io.WriteCloser
		)
		if id, err = common.GenId(); err != nil {
			return
		}
		cPath := path.Join(p.opts.CacheDir, fmt.Sprintf("icapsftp-%s.dat", id))
		if cfw, err = os.Create(cPath); err != nil {
			return
		}
		p.cPath = cPath
		if p.efw, err = common.AgeEncrypt(cfw, p.ic.GetAgeRec()); err != nil {
			return
		}
		p.lgr.Debug("pWriterImpl.Write", "cache", p.cPath)
	}

	n, err = p.icw.Write(buf)
	p.lgr.Debug("pWriterImpl.Write", "n", n, "err", err)
	if err == nil {
		_, err = p.efw.Write(buf)
	}
	return
}
