package csavsftp

import (
	"fmt"
	"io"

	"github.com/pkg/sftp"
)

type sftpWriter struct {
	writer  *sftp.File
	ln      int64
	written int64
	cb      func()
	closed  bool
}

// Close implements [io.WriteCloser].
func (s *sftpWriter) Close() error {
	if s.closed {
		return s.writer.Close()
	}
	s.cb()
	s.closed = true
	err := s.writer.Close()
	if err != nil {
		return err
	}
	if s.ln >= 0 && s.written != s.ln {
		return fmt.Errorf("sftpWriter: written %d != %d", s.written, s.ln)
	}
	return nil
}

// Write implements [io.WriteCloser].
func (s *sftpWriter) Write(p []byte) (n int, err error) {
	n, err = s.writer.Write(p)
	if err != nil {
		return
	}
	s.written += int64(n)
	if s.ln >= 0 && s.written > s.ln {
		return n, fmt.Errorf("sftpWriter: written %d > %d", s.written, s.ln)
	}
	return
}

var _ io.WriteCloser = &sftpWriter{}
