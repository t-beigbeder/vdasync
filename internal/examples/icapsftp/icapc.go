package icapsftp

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/t-beigbeder/vdasync/internal/common"
)

type vdaIcapcClient struct {
	lgr   *slog.Logger
	svAds chan string // "icap://127.0.0.1:1344/avscan"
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
	RespmodRequest(rc io.ReadCloser) (*VdaIcapResp, error)
}

var _ VdaIcapClient = &vdaIcapcClient{}

func (ic *vdaIcapcClient) RespmodRequest(
	rc io.ReadCloser,
) (*VdaIcapResp, error) {
	if ic.lgr != nil {
		ic.lgr.Debug("allocating")
	}
	svAd := <- ic.svAds
	defer func() {
		if ic.lgr != nil {
			ic.lgr.Debug("releasing", "svAd", svAd)
		}
		ic.svAds <- svAd
	}()
	if ic.lgr != nil {
		ic.lgr.Debug("allocated", "svAd", svAd)
	}
	return nil, nil
}

func MakeVdaIcapClient(
	lgr *slog.Logger,
	serversAddrs []string,
) (VdaIcapClient, error) {
	svAds := make(chan string, len(serversAddrs))
	for _, serversAddr := range serversAddrs {
		svAds <- serversAddr
	}
	return &vdaIcapcClient{lgr: lgr, svAds: svAds}, nil
}
