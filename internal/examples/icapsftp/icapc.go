package icapsftp

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/t-beigbeder/vdasync/internal/common"
)

type vdaIcapcClient struct {
	lgr          *slog.Logger
	svAdIxs      chan int
	serversAddrs []string // "icap://127.0.0.1:1344/avscan"
}

var _ common.LgrSetter = &vdaIcapcClient{}

// GetLgr implements [common.LgrSetter].
func (ic *vdaIcapcClient) GetLgr() *slog.Logger {
	return ic.lgr
}

// SetLgr implements [common.LgrSetter].
func (ic *vdaIcapcClient) SetLgr(lgr *slog.Logger) {
	ic.lgr = lgr
}

type VdaIcapResp struct {
	ViolationsFound bool
	StatusCode      int
	Header          http.Header
}

type VdaIcapClient interface {
	common.LgrSetter
	Respmod(rc io.ReadCloser) (*VdaIcapResp, error)
}

var _ VdaIcapClient = &vdaIcapcClient{}

func (ic *vdaIcapcClient) Respmod(rc io.ReadCloser) (*VdaIcapResp, error) {
	return nil, nil
}

func MakeVdaIcapClient(
	lgr *slog.Logger,
	serversAddrs []string,
) (VdaIcapClient, error) {

	return &vdaIcapcClient{lgr: lgr, serversAddrs: serversAddrs}, nil
}
