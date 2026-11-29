package localfiles

import (
	"io"
	"io/fs"
	"os"
	"path"

	"github.com/t-beigbeder/vdasync/dssa"
	"github.com/t-beigbeder/vdasync/internal/common"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/share"
)

type localFiles struct {
	share.SessionManagerImpl
	crossOsSafe bool
}

// NewSession implements [dssa.Dssa].
func (d *localFiles) NewSession() error {
	return d.NewSessionTr()
}

// EndSession implements [dssa.Dssa].
func (d *localFiles) EndSession() error {
	return d.EndSessionTr()
}

// IsGrpcClient implements [dssa.Dssa].
func (d *localFiles) IsGrpcClient() bool { return false }

// DssInfo implements [dssa.Dssa].
func (d *localFiles) DssInfo() string {
	return "localFiles"
}

// List implements [dssa.Dssa].
func (d *localFiles) List(path_ string) ([]*dssa.DataEntry, error) {
	if err := common.FileNameIsSafe(path.Base(path_), d.crossOsSafe); err != nil {
		return nil, err
	}
	des, err := os.ReadDir(path_)
	if err != nil {
		return nil, err
	}
	dtes := []*dssa.DataEntry{}
	for _, de := range des {
		if err := common.FileNameIsSafe(de.Name(), d.crossOsSafe); err != nil {
			return nil, err
		}
		cPath := path.Join(path_, de.Name())
		dte, err := d.Stat(cPath)
		if err != nil {
			dte = &dssa.DataEntry{IsDir: de.IsDir(), Path: cPath, Error: err}
		}
		dtes = append(dtes, dte)
	}
	return dtes, nil
}

// Mkdir implements [dssa.Dssa].
func (d *localFiles) Mkdir(de *dssa.DataEntry) error {
	if err := common.FileNameIsSafe(path.Base(de.Path), d.crossOsSafe); err != nil {
		return err
	}
	ugor := []dssa.Rights{de.UserRights, de.GroupRights, de.OtherRights}
	err := os.Mkdir(de.Path, common.Rights2Mod([3]dssa.Rights(ugor)))
	return err
}

// Stat implements [dssa.Dssa].
func (d *localFiles) Stat(path_ string) (*dssa.DataEntry, error) {
	if err := common.FileNameIsSafe(path.Base(path_), d.crossOsSafe); err != nil {
		return nil, err
	}
	fi, err := os.Lstat(path_)
	if err != nil {
		return &dssa.DataEntry{Path: path_, Error: err, ErrNotExist: os.IsNotExist(err)}, err
	}
	isOther := fi.Mode().Type()&(fs.ModeNamedPipe|fs.ModeSocket|fs.ModeDevice|fs.ModeCharDevice|fs.ModeIrregular) != 0
	if isOther {
		err = common.ErrUnhandledFileType
		return &dssa.DataEntry{Path: path_, Error: err}, err
	}
	isSymlink := fi.Mode().Type()&fs.ModeSymlink != 0
	var linkTarget string
	if isSymlink {
		linkTarget, err = os.Readlink(path_)
		if err != nil {
			return nil, err
		}
	}
	ugIds, ugoRights := common.GetAccessRights(fi)
	return &dssa.DataEntry{
		IsDir:         fi.IsDir(),
		Path:          path_,
		Size:          fi.Size(),
		Mtime:         fi.ModTime().Unix(),
		User:          ugIds[0],
		UserRights:    ugoRights[0],
		Group:         ugIds[1],
		GroupRights:   ugoRights[1],
		OtherRights:   ugoRights[2],
		IsSymLink:     isSymlink,
		SymLinkTarget: linkTarget,
	}, nil
}

// SetStat implements [dssa.Dssa].
func (d *localFiles) SetStat(de *dssa.DataEntry, noPerm, noMtime bool) error {
	if err := common.FileNameIsSafe(path.Base(de.Path), d.crossOsSafe); err != nil {
		return err
	}
	if !noPerm && !de.IsSymLink {
		if err := common.SetAccessRights(
			de.Path, [2]int{de.User, de.Group},
			[3]dssa.Rights{de.UserRights, de.GroupRights, de.OtherRights}); err != nil {
			return err
		}
	}
	if !noMtime {
		if err := common.Lutimes(de.Path, de.Mtime); err != nil {
			return err
		}
	}
	return nil
}

// Checksum implements [dssa.Dssa].
func (d *localFiles) Checksum(algos string, path_ string) (string, error) {
	return common.FileChecksum(path_, algos)
}

// GetReader implements [dssa.Dssa].
func (d *localFiles) GetReadCloser(path_ string) (io.ReadCloser, error) {
	if err := common.FileNameIsSafe(path.Base(path_), d.crossOsSafe); err != nil {
		return nil, err
	}
	return os.Open(path_)
}

// GetLenReadCloser implements [dssa.DssaRwLen].
func (d *localFiles) GetLenReadCloser(path_ string) (io.ReadCloser, int64, error) {
	if err := common.FileNameIsSafe(path.Base(path_), d.crossOsSafe); err != nil {
		return nil, 0, err
	}
	rf, err := os.Open(path_)
	if err != nil {
		return nil, 0, err
	}
	rfi, err := rf.Stat()
	if err != nil {
		return nil, 0, err
	}
	return rf, rfi.Size(), nil
}

// GetWriter implements [dssa.Dssa].
func (d *localFiles) GetWriteCloser(path_ string) (io.WriteCloser, error) {
	if err := common.FileNameIsSafe(path.Base(path_), d.crossOsSafe); err != nil {
		return nil, err
	}
	return os.Create(path_)
}

// GetLenWriteCloser implements [dssa.DssaRwLen].
func (d *localFiles) GetLenWriteCloser(path_ string, ln int64) (io.WriteCloser, error) {
	wc, err := d.GetWriteCloser(path_)
	if err != nil {
		return nil, err
	}
	return makeLfLenWriter(ln, wc), nil
}

// Rm implements [dssa.Dssa].
func (d *localFiles) Rm(path_ string) error {
	if err := common.FileNameIsSafe(path.Base(path_), d.crossOsSafe); err != nil {
		return err
	}
	return os.Remove(path_)
}

// Symlink implements [dssa.Dssa].
func (d *localFiles) Symlink(old string, new_ string) error {
	if err := common.FileNameIsSafe(path.Base(new_), d.crossOsSafe); err != nil {
		return err
	}
	return os.Symlink(old, new_)
}

func MakeLocalFilesDssa() dssa.DssaRwLen {
	return &localFiles{}
}

var _ dssa.SessionManager = &localFiles{}
