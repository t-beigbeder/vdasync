package s3msts

import (
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"time"

	"github.com/t-beigbeder/vdasync/dssa"
	"github.com/t-beigbeder/vdasync/internal/common"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/metasts"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/share"
	"github.com/t-beigbeder/vdasync/internal/s3common"
)

type S3DssaWithMsts interface {
	dssa.DssaRwLen
	RootPrefix() string
	S3Repo() *s3common.S3RepoClient
	Msts() metasts.MetaStorageSvc
}

// s3MetaSts implements dssa.Dssa to store data files as s3 objects
// and delegate meta data storage to a MetaStorageSvc
type s3MetaSts struct {
	share.SessionManagerImpl
	trId       int
	lgr        *slog.Logger
	rootPrefix string
	s3repo     *s3common.S3RepoClient
	msts       metasts.MetaStorageSvc
}

// RootPrefix implements [S3DssaWithMsts].
func (s3m *s3MetaSts) RootPrefix() string {
	return s3m.rootPrefix
}

// Msts implements [S3DssaWithMsts].
func (s3m *s3MetaSts) Msts() metasts.MetaStorageSvc {
	return s3m.msts
}

// S3Repo implements [S3DssaWithMsts].
func (s3m *s3MetaSts) S3Repo() *s3common.S3RepoClient {
	return s3m.s3repo
}

// OpenSession implements [dssa.SessionManager].
func (s3m *s3MetaSts) OpenSession() (int, error) {
	s3m.lgr.Debug("s3MetaSts.OpenSession")
	id, err := s3m.SessionManagerImpl.OpenSession()
	if err != nil {
		return 0, err
	}
	if err = s3m.Msts().NewSession(); err != nil {
		return 0, err
	}
	return id, nil
}

// CloseSession implements [dssa.SessionManager].
func (s3m *s3MetaSts) CloseSession(id int) error {
	s3m.lgr.Debug("s3MetaSts.CloseSession")
	if err := s3m.Msts().EndSession(); err != nil {
		return err
	}
	return s3m.SessionManagerImpl.CloseSession(id)
}

// NewSession implements [S3DssaWithMsts].
func (s3m *s3MetaSts) NewSession() (err error) {
	s3m.trId, err = s3m.OpenSession()
	return
}

// EndSession implements [S3DssaWithMsts].
func (s3m *s3MetaSts) EndSession() error {
	return s3m.CloseSession(s3m.trId)
}

// IsGrpcClient implements [dssa.Dssa].
func (s3m *s3MetaSts) IsGrpcClient() bool { return false }

// DssInfo implements [dssa.Dssa].
func (s3m *s3MetaSts) DssInfo() string {
	return fmt.Sprintf("vdas3 rootPrefix %s", s3m.rootPrefix)
}

func (s3m *s3MetaSts) getDe(path_ string) (*dssa.DataEntry, error) {
	ok, err := s3m.msts.Exists(path_)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return s3m.msts.Get(path_)
}

// List implements [dssa.Dssa].
func (s3m *s3MetaSts) List(path_ string) ([]*dssa.DataEntry, error) {
	return s3m.msts.List(path_)
}

// Mkdir implements [dssa.Dssa].
func (s3m *s3MetaSts) Mkdir(de *dssa.DataEntry) error {
	de.IsDir = true // implicit for localfiles
	if err := s3m.msts.Put(de); err != nil {
		return err
	}
	pp := path.Dir(de.Path)
	if de.Path == "/" {
		pp = "/.."
	}
	pde, err := s3m.msts.Get(pp)
	if err != nil {
		return err
	}
	pde.Mtime = time.Now().Unix()
	return nil
}

// Stat implements [dssa.Dssa].
func (s3m *s3MetaSts) Stat(path_ string) (*dssa.DataEntry, error) {
	de, err := s3m.getDe(path_)
	if err != nil {
		return nil, err
	}
	if de == nil {
		de = &dssa.DataEntry{Path: path_, Error: fs.ErrNotExist, ErrNotExist: true}
	}
	return de, de.Error
}

// SetStat implements [dssa.Dssa].
func (s3m *s3MetaSts) SetStat(de *dssa.DataEntry, noPerm bool, noMtime bool) error {
	ede, err := s3m.getDe(de.Path)
	if err != nil {
		return err
	}
	cde := *de
	if ede != nil {
		if noPerm {
			cde.User, cde.UserRights = ede.User, ede.UserRights
			cde.Group, cde.GroupRights = ede.Group, ede.GroupRights
			cde.OtherRights = ede.OtherRights
		}
		if noMtime {
			cde.Mtime = ede.Mtime
		}
	}
	return s3m.msts.Put(&cde)
}

// Checksum implements [dssa.Dssa].
func (s3m *s3MetaSts) Checksum(algos string, path_ string) (string, error) {
	return common.DssaEntryChecksum(s3m, path_, algos)
}

// GetReadCloser implements [dssa.Dssa].
func (s3m *s3MetaSts) GetReadCloser(path_ string) (io.ReadCloser, error) {
	return s3m.s3repo.GetReadCloser(path.Join(s3m.rootPrefix, path_))
}

// GetLenReadCloser implements [dssa.DssaRwLen].
func (s3m *s3MetaSts) GetLenReadCloser(path_ string) (io.ReadCloser, int64, error) {
	de, err := s3m.Stat(path_)
	if err != nil {
		return nil, 0, err
	}
	rc, err := s3m.s3repo.GetReadCloser(path.Join(s3m.rootPrefix, path_))
	if err != nil {
		return nil, 0, err
	}
	return rc, de.Size, nil
}

// GetWriteCloser implements [dssa.Dssa].
func (s3m *s3MetaSts) GetWriteCloser(path_ string) (io.WriteCloser, error) {
	return s3m.GetLenWriteCloser(path_, -1)
}

// GetLenWriteCloser implements [dssa.Dssa].
func (s3m *s3MetaSts) GetLenWriteCloser(path_ string, ln int64) (io.WriteCloser, error) {
	de, err := s3m.getDe(path_)
	if err != nil {
		return nil, err
	}
	return &s3common.ApiWriter{
		Key: path.Join(s3m.rootPrefix, path_),
		Rc:  s3m.s3repo,
		CloseCb: func(nWritten int64, err error) {
			if err != nil {
				return
			}
			if de == nil {
				de = &dssa.DataEntry{
					Path:       path_,
					Size:       nWritten,
					Mtime:      time.Now().Unix(),
					User:       os.Getuid(),
					UserRights: dssa.Rights{Read: true, Write: true},
				}
			} else {
				de.Size = nWritten
				de.Mtime = time.Now().Unix()
			}
			s3m.msts.Put(de)
		},
		Lgr: s3m.lgr,
	}, nil
}

// Rm implements [dssa.Dssa].
func (s3m *s3MetaSts) Rm(path_ string) error {
	ok, err := s3m.msts.Exists(path_)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("s3MetaSts.Rm: %s: no such file or directory", path_)
	}
	de, err := s3m.msts.Get(path_)
	if err != nil {
		return err
	}
	if !de.IsDir && !de.IsSymLink {
		if err = s3m.s3repo.DeleteObject(path.Join(s3m.rootPrefix, path_)); err != nil {
			return err
		}
	}
	err = s3m.msts.Del(path_)
	if err != nil {
		return err
	}
	pp := path.Dir(path_)
	pde, err := s3m.msts.Get(pp)
	if err != nil {
		return err
	}
	pde.Mtime = time.Now().Unix()
	return nil
}

// Symlink implements [dssa.Dssa].
func (s3m *s3MetaSts) Symlink(old string, new_ string) error {
	de, err := s3m.getDe(new_)
	if err != nil {
		return err
	}
	if de != nil {
		return fs.ErrExist
	}
	de = &dssa.DataEntry{
		Path:          new_,
		IsSymLink:     true,
		SymLinkTarget: old,
		Mtime:         time.Now().Unix(),
		User:          os.Getuid(),
		UserRights:    dssa.Rights{Read: true, Write: true, Execute: true},
	}
	if err = s3m.msts.Put(de); err != nil {
		return err
	}
	pp := path.Dir(new_)
	pde, err := s3m.msts.Get(pp)
	if err != nil {
		return err
	}
	pde.Mtime = time.Now().Unix()
	return nil
}

const (
	MSTS_M2S3 = iota
	MSTS_FUTURE
)

var _ dssa.Dssa = &s3MetaSts{}
var _ dssa.SessionManager = &s3MetaSts{}

func MakeS3MstsDssa(
	lgr *slog.Logger, profileName, bucketName,
	rootPrefix string, type_ int,
) (ds S3DssaWithMsts, err error) {

	var (
		s3repo *s3common.S3RepoClient
		msts   metasts.MetaStorageSvc
	)

	switch type_ {
	case MSTS_M2S3:
		if msts, err = MakeM2S3MetaStorageSvc(lgr, profileName, bucketName, rootPrefix); err != nil {
			return
		}
	default:
		return nil, fmt.Errorf("MakeS3MstsDssa: type %v not yet implemented", type_)
	}
	if s3repo, err = s3common.NewS3RepoClient(lgr, profileName, bucketName); err != nil {
		return
	}
	ds = &s3MetaSts{lgr: lgr, rootPrefix: rootPrefix, s3repo: s3repo, msts: msts}
	return
}
