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

type VdaIcapClient interface {
	common.LgrSetter
	GetLenWriteCloser(string, int64) (io.WriteCloser, error)
}

var _ VdaIcapClient = &vdaIcapcClient{}

func (ic *vdaIcapcClient) GetLenWriteCloser(
	name string, ln int64,
) (io.WriteCloser, error) {
	ic.lgr.Debug("allocating")
	svAd := <-ic.svAds
	defer func() {
		ic.lgr.Debug("releasing", "svAd", svAd)
		ic.svAds <- svAd
	}()
	ic.lgr.Debug("allocated", "svAd", svAd)
	return nil, nil
}

func MakeVdaIcapClient(
	lgr *slog.Logger,
	serversAddrs []string,
) (VdaIcapClient, error) {
	if lgr == nil {
		lgr = common.GetNullLogger()
	}
	svAds := make(chan string, len(serversAddrs))
	for _, serversAddr := range serversAddrs {
		svAds <- serversAddr
	}
	return &vdaIcapcClient{lgr: lgr, svAds: svAds}, nil
}
