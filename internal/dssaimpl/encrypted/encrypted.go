package encrypted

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
)

type EncryptedDssa interface {
	dssa.DssaRwLen
	Underlying() dssa.Dssa
	Msts() metasts.MetaStorageSvc
	SetSessionMonitor(SessionMonitor)
}

// encryptedDssaImpl implements dssa.Dssa to store data files encrypted
// in underlying dssa
type encryptedDssaImpl struct {
	share.SessionManagerImpl
	trId                int
	lgr                 *slog.Logger
	underlying          dssa.Dssa
	rootPath            string
	msts                metasts.MetaStorageSvc
	ageRecipients       []string
	ageIdentitiesGetter func() []string
	sm                  SessionMonitor
}

// SetSessionMonitor implements [EncryptedDssa].
func (ed *encryptedDssaImpl) SetSessionMonitor(sm SessionMonitor) {
	ed.sm = sm
}

func (ed *encryptedDssaImpl) somethingServed() {
	if ed.sm != nil {
		ed.sm.SomethingServed()
	}
}

func (ed *encryptedDssaImpl) writingServed() {
	if ed.sm != nil {
		ed.sm.WritingServed()
	}
}

// Msts implements [EncryptedDssa].
func (ed *encryptedDssaImpl) Msts() metasts.MetaStorageSvc {
	return ed.msts
}

// Underlying implements [EncryptedDssa].
func (ed *encryptedDssaImpl) Underlying() dssa.Dssa {
	return ed.underlying
}

func (ed *encryptedDssaImpl) getDe(path_ string) (*dssa.DataEntry, error) {
	ok, err := ed.msts.Exists(path_)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return ed.msts.Get(path_)
}

func (ed *encryptedDssaImpl) actualPath(de *dssa.DataEntry) string {
	return path.Join(ed.rootPath, common.Id2Path(de.Id))
}

// OpenSession implements [dssa.SessionManager].
func (ed *encryptedDssaImpl) OpenSession() (int, error) {
	ed.lgr.Debug("encryptedDssaImpl.OpenSession")
	id, err := ed.SessionManagerImpl.OpenSession()
	if err != nil {
		return 0, err
	}
	if err = ed.msts.NewSession(); err != nil {
		return 0, err
	}
	return id, nil
}

// CloseSession implements [dssa.SessionManager].
func (ed *encryptedDssaImpl) CloseSession(id int) error {
	ed.lgr.Debug("encryptedDssaImpl.CloseSession")
	if err := ed.msts.EndSession(); err != nil {
		return err
	}
	return ed.SessionManagerImpl.CloseSession(id)
}

// NewSession implements [dssa.Dssa].
func (ed *encryptedDssaImpl) NewSession() (err error) {
	ed.trId, err = ed.OpenSession()
	return
}

// EndSession implements [dssa.Dssa].
func (ed *encryptedDssaImpl) EndSession() error {
	return ed.CloseSession(ed.trId)
}

// IsGrpcClient implements [dssa.Dssa].
func (ed *encryptedDssaImpl) IsGrpcClient() bool { return false }

// DssInfo implements [dssa.Dssa].
func (ed *encryptedDssaImpl) DssInfo() string {
	return fmt.Sprintf("encrypted underlying %s rootPath %s", ed.underlying.DssInfo(), ed.rootPath)
}

// List implements [dssa.Dssa].
func (ed *encryptedDssaImpl) List(path_ string) ([]*dssa.DataEntry, error) {
	ed.somethingServed()
	return ed.msts.List(path_)
}

// Mkdir implements [dssa.Dssa].
func (ed *encryptedDssaImpl) Mkdir(de *dssa.DataEntry) error {
	ed.writingServed()
	de.IsDir = true // implicit for localfiles
	if err := ed.msts.Put(de); err != nil {
		return err
	}
	pp := path.Dir(de.Path)
	if de.Path == "/" {
		pp = "/.."
	}
	pde, err := ed.msts.Get(pp)
	if err != nil {
		return err
	}
	pde.Mtime = time.Now().Unix()
	return nil
}

func (ed *encryptedDssaImpl) doStat(path_ string) (*dssa.DataEntry, error) {
	de, err := ed.getDe(path_)
	if err != nil {
		return nil, err
	}
	if de == nil {
		de = &dssa.DataEntry{Path: path_, Error: fs.ErrNotExist, ErrNotExist: true}
	}
	return de, de.Error
}

// Stat implements [dssa.Dssa].
func (ed *encryptedDssaImpl) Stat(path_ string) (*dssa.DataEntry, error) {
	ed.somethingServed()
	return ed.doStat(path_)
}

// SetStat implements [dssa.Dssa].
func (ed *encryptedDssaImpl) SetStat(de *dssa.DataEntry, noPerm bool, noMtime bool) error {
	ed.writingServed()
	ede, err := ed.getDe(de.Path)
	if err != nil {
		return err
	}
	cde := *de
	if ede != nil {
		cde.Id = ede.Id
		if noPerm {
			cde.User, cde.UserRights = ede.User, ede.UserRights
			cde.Group, cde.GroupRights = ede.Group, ede.GroupRights
			cde.OtherRights = ede.OtherRights
		}
		if noMtime {
			cde.Mtime = ede.Mtime
		}
	}
	return ed.msts.Put(&cde)
}

// Checksum implements [dssa.Dssa].
func (ed *encryptedDssaImpl) Checksum(algos, path_ string) (string, error) {
	return common.DssaEntryChecksum(ed, path_, algos)
	// if !ed.underlyingCheck || !underIsGc {
}

func (ed *encryptedDssaImpl) doGetReadCloser(path_ string) (io.ReadCloser, error) {
	de, err := ed.getDe(path_)
	if err != nil {
		return nil, err
	}
	if de == nil {
		return nil, fs.ErrNotExist
	}
	sr, err := ed.underlying.GetReadCloser(ed.actualPath(de))
	if err != nil {
		return nil, err
	}
	return makeEReader(sr, ed.ageIdentitiesGetter()...)
}

// GetReadCloser implements [dssa.Dssa].
func (ed *encryptedDssaImpl) GetReadCloser(path_ string) (io.ReadCloser, error) {
	ed.somethingServed()
	return ed.doGetReadCloser(path_)
}

// GetLenReadCloser implements [dssa.DssaRwLen].
func (ed *encryptedDssaImpl) GetLenReadCloser(path_ string) (io.ReadCloser, int64, error) {
	ed.somethingServed()
	de, err := ed.doStat(path_)
	if err != nil {
		return nil, 0, err
	}
	rc, err := ed.doGetReadCloser(path_)
	if err != nil {
		return nil, 0, err
	}
	return rc, de.Size, nil
}

func (ed *encryptedDssaImpl) doGetWriteCloser(path_ string, ln int64) (io.WriteCloser, error) {
	de, err := ed.getDe(path_)
	if err != nil {
		return nil, err
	}
	if de == nil {
		id, err := common.GenId()
		if err != nil {
			return nil, err
		}
		de = &dssa.DataEntry{
			Path:       path_,
			Id:         id,
			User:       os.Getuid(),
			UserRights: dssa.Rights{Read: true, Write: true},
		}
		if err = common.MakeParents(ed.underlying, path.Dir(ed.actualPath(de))); err != nil {
			return nil, err
		}
	}
	tw, err := ed.underlying.GetWriteCloser(ed.actualPath(de))
	if err != nil {
		return nil, err
	}
	ewc, err := makeEWriter(
		ed.lgr,
		tw,
		ln,
		func(nWritten int64, err error) {
			ed.lgr.Debug("encryptedDssaImpl.GetWriteCloser.closeCb", "path", path_, "err", err)
			if err != nil {
				return
			}
			de.Size = nWritten
			de.Mtime = time.Now().Unix()
			ed.msts.Put(de)
		},
		ed.ageRecipients...,
	)
	ed.lgr.Debug("encryptedDssaImpl.GetWriteCloser", "path", path_, "err", err)
	return ewc, err
}

// GetWriteCloser implements [dssa.Dssa].
func (ed *encryptedDssaImpl) GetWriteCloser(path_ string) (io.WriteCloser, error) {
	ed.writingServed()
	return ed.doGetWriteCloser(path_, -1)
}

// GetLenWriteCloser implements [dssa.DssaRwLen].
func (ed *encryptedDssaImpl) GetLenWriteCloser(path_ string, ln int64) (io.WriteCloser, error) {
	ed.writingServed()
	return ed.doGetWriteCloser(path_, ln)
}

// Rm implements [dssa.Dssa].
func (ed *encryptedDssaImpl) Rm(path_ string) error {
	ed.writingServed()
	de, err := ed.getDe(path_)
	if err != nil {
		return err
	}
	if de == nil {
		return fmt.Errorf("encryptedDssaImpl.Rm: %s: no such file or directory", path_)
	}
	if !de.IsDir && !de.IsSymLink {
		if err = ed.underlying.Rm(ed.actualPath(de)); err != nil { // FIXME
			return err
		}
	}
	err = ed.msts.Del(path_)
	if err != nil {
		return err
	}
	pp := path.Dir(path_)
	pde, err := ed.msts.Get(pp)
	if err != nil {
		return err
	}
	pde.Mtime = time.Now().Unix()
	return nil
}

// Symlink implements [dssa.Dssa].
func (ed *encryptedDssaImpl) Symlink(old string, new_ string) error {
	ed.writingServed()
	de, err := ed.getDe(new_)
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
	if err = ed.msts.Put(de); err != nil {
		return err
	}
	pp := path.Dir(new_)
	pde, err := ed.msts.Get(pp)
	if err != nil {
		return err
	}
	pde.Mtime = time.Now().Unix()
	return nil
}

var _ dssa.Dssa = &encryptedDssaImpl{}
var _ EncryptedDssa = &encryptedDssaImpl{}
var _ dssa.SessionManager = &encryptedDssaImpl{}

func MakeEncryptedDssa(
	lgr *slog.Logger, underlying dssa.Dssa, rootPath string,
	ageIdentities []string, ageRecipients []string,
	repair bool,
) (EncryptedDssa, error) {
	dss := &encryptedDssaImpl{
		lgr:        lgr,
		underlying: underlying,
		rootPath:   rootPath,
		msts: &m2edsvc{
			M2StSvc: metasts.M2StSvc{
				Lgr:       lgr,
				HasRepair: repair,
				StSvc: &m2edsStSvc{
					lgr:                 lgr,
					dss:                 underlying,
					rootPath:            rootPath,
					ageIdentitiesGetter: func() []string { return ageIdentities },
					ageRecipients:       ageRecipients,
				},
			},
		},
		ageIdentitiesGetter: func() []string { return ageIdentities },
		ageRecipients:       ageRecipients,
	}
	return dss, nil
}
