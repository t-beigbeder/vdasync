package proxy

import (
	"fmt"
	"io"
	"log/slog"

	"github.com/t-beigbeder/vdasync/dssa"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/grpcclient"
	"github.com/t-beigbeder/vdasync/internal/remote"
)

type ProxyDssa interface {
	dssa.DssaRwLen
	Underlying() dssa.DssaRwLen
}

type ProxyHdlArgs struct {
	SessionId int
	Path      string
	De        *dssa.DataEntry
	NoPerm    bool
	NoMtime   bool
	Algos     string
	Old       string
	New       string
	RC        io.ReadCloser
	Ln        int64
	WC        io.WriteCloser
	Buf       []byte
}

type ProxyHdlRess struct {
	SessionId int
	Number    int
	Err       error
	Des       []*dssa.DataEntry
	De        *dssa.DataEntry
	RC        io.ReadCloser
	Ln        int64
	WC        io.WriteCloser
	ChSums    string
	NRdWr     int
}

type ProxyHandler interface {
	Handle(fcName string, args *ProxyHdlArgs) *ProxyHdlRess
}

type proxyDssa struct {
	lgr        *slog.Logger
	underlying dssa.DssaRwLen
	handler    ProxyHandler
}

// OpenSession implements [dssa.SessionManager].
func (pd *proxyDssa) OpenSession() (int, error) {
	ress := pd.handler.Handle("OpenSession", &ProxyHdlArgs{})
	return ress.SessionId, ress.Err
}

// CloseSession implements [dssa.SessionManager].
func (pd *proxyDssa) CloseSession(id int) error {
	ress := pd.handler.Handle("CloseSession", &ProxyHdlArgs{SessionId: id})
	return ress.Err
}

// SessionsNumber implements [dssa.SessionManager].
func (pd *proxyDssa) SessionsNumber() int {
	ress := pd.handler.Handle("SessionsNumber", &ProxyHdlArgs{})
	return ress.Number
}

// NewSessionTr implements [dssa.SessionManager].
func (pd *proxyDssa) NewSessionTr() error {
	panic("unimplemented")
}

// EndSessionTr implements [dssa.SessionManager].
func (pd *proxyDssa) EndSessionTr() error {
	panic("unimplemented")
}

// NewSession implements [ProxyDssa].
func (pd *proxyDssa) NewSession() error {
	ress := pd.handler.Handle("NewSession", &ProxyHdlArgs{})
	return ress.Err
}

// EndSession implements [ProxyDssa].
func (pd *proxyDssa) EndSession() error {
	ress := pd.handler.Handle("EndSession", &ProxyHdlArgs{})
	return ress.Err
}

// IsGrpcClient implements [dssa.Dssa].
func (pd *proxyDssa) IsGrpcClient() bool { return pd.underlying.IsGrpcClient() }

// DssInfo implements [dssa.Dssa].
func (pd *proxyDssa) DssInfo() string {
	return fmt.Sprintf("proxy %T for %s", pd.handler, pd.underlying.DssInfo())
}

// List implements [ProxyDssa].
func (pd *proxyDssa) List(path_ string) ([]*dssa.DataEntry, error) {
	ress := pd.handler.Handle("List", &ProxyHdlArgs{Path: path_})
	return ress.Des, ress.Err
}

// Mkdir implements [ProxyDssa].
func (pd *proxyDssa) Mkdir(de *dssa.DataEntry) error {
	ress := pd.handler.Handle("Mkdir", &ProxyHdlArgs{De: de})
	return ress.Err
}

// Stat implements [ProxyDssa].
func (pd *proxyDssa) Stat(path_ string) (*dssa.DataEntry, error) {
	ress := pd.handler.Handle("Stat", &ProxyHdlArgs{Path: path_})
	return ress.De, ress.Err
}

// SetStat implements [ProxyDssa].
func (pd *proxyDssa) SetStat(de *dssa.DataEntry, noPerm bool, noMtime bool) error {
	ress := pd.handler.Handle("SetStat", &ProxyHdlArgs{De: de, NoPerm: noPerm, NoMtime: noMtime})
	return ress.Err
}

// Checksum implements [ProxyDssa].
func (pd *proxyDssa) Checksum(algos string, path_ string) (string, error) {
	ress := pd.handler.Handle("Checksum", &ProxyHdlArgs{Algos: algos, Path: path_})
	return ress.ChSums, ress.Err
}

// GetReadCloser implements [ProxyDssa].
func (pd *proxyDssa) GetReadCloser(path_ string) (io.ReadCloser, error) {
	ress := pd.handler.Handle("GetReadCloser", &ProxyHdlArgs{Path: path_})
	return ress.RC, ress.Err
}

// GetLenReadCloser implements [ProxyDssa].
func (pd *proxyDssa) GetLenReadCloser(path_ string) (io.ReadCloser, int64, error) {
	ress := pd.handler.Handle("GetLenReadCloser", &ProxyHdlArgs{Path: path_})
	return ress.RC, ress.Ln, ress.Err
}

// GetWriteCloser implements [ProxyDssa].
func (pd *proxyDssa) GetWriteCloser(path_ string) (io.WriteCloser, error) {
	ress := pd.handler.Handle("GetWriteCloser", &ProxyHdlArgs{Path: path_})
	return ress.WC, ress.Err
}

// GetWriteCloser implements [ProxyDssa].
func (pd *proxyDssa) GetLenWriteCloser(path_ string, ln int64) (io.WriteCloser, error) {
	ress := pd.handler.Handle("GetLenWriteCloser", &ProxyHdlArgs{Path: path_, Ln: ln})
	return ress.WC, ress.Err
}

// Rm implements [ProxyDssa].
func (pd *proxyDssa) Rm(path_ string) error {
	ress := pd.handler.Handle("Rm", &ProxyHdlArgs{Path: path_})
	return ress.Err
}

// Symlink implements [ProxyDssa].
func (pd *proxyDssa) Symlink(old string, new_ string) error {
	ress := pd.handler.Handle("Symlink", &ProxyHdlArgs{Old: old, New: new_})
	return ress.Err
}

// Underlying implements [ProxyDssa].
func (pd *proxyDssa) Underlying() dssa.DssaRwLen {
	return pd.underlying
}

// GetClient implements [grpcclient.GrpcClient].
func (pd *proxyDssa) GetClient() remote.OpeDssaClient {
	if !pd.underlying.IsGrpcClient() {
		panic(fmt.Sprintf("proxied DSS is not a gRPC client (%T)", pd.underlying))
	}
	gc, _ := pd.underlying.(grpcclient.GrpcClient)
	if gc == nil {
		return nil
	}
	return gc.GetClient()
}

var _ grpcclient.GrpcClient = &proxyDssa{}
var _ dssa.Dssa = &proxyDssa{}
var _ dssa.SessionManager = &proxyDssa{}

func MakeProxyDssa(
	lgr *slog.Logger, underlying dssa.DssaRwLen, handler ProxyHandler,
) ProxyDssa {
	if handler == nil {
		handler = &noOpHandler{lgr: lgr, underlying: underlying}
	}
	return &proxyDssa{lgr: lgr, underlying: underlying, handler: handler}
}
