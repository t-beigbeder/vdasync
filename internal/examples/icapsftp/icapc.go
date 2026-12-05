package icapsftp

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	icapclient "github.com/t-beigbeder/icap-client"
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

func (ic *vdaIcapcClient) respmodReq(svAd string, name string, ln int64, rc io.ReadCloser) error {
	hu := fmt.Sprintf("http://localhost/%s", name)
	httpReq, err := http.NewRequest(http.MethodGet, hu, nil)
	if err != nil {
		return err
	}
	httpResp := &http.Response{
		Status:     "200 OK",
		StatusCode: http.StatusOK,
		Proto:      "HTTP/1.0",
		ProtoMajor: 1,
		ProtoMinor: 0,
		Header: http.Header{
			"Content-Type":   []string{"application/octet-stream"},
			"Content-Length": []string{fmt.Sprintf("%d", ln)},
		},
		ContentLength: ln,
		Body:          rc,
	}
	req, err := icapclient.NewRequest(context.Background(), icapclient.MethodRESPMOD, svAd, httpReq, httpResp)
	if err != nil {
		return err
	}
	client, err := icapclient.NewClient()
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	sc := resp.StatusCode
	xvf := resp.Header.Get("X-Violations-Found")
	xif := resp.Header.Get("X-Infection-Found")
	ic.lgr.Debug("respmodReq", "sc", sc, "xvf", xvf, "xif", xif)
	return nil
}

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
	ir, iw := newIcWriter(ic.lgr)
	go func() {
		var err error
		defer func() {
			if err != nil {
				ir.err = err
			}
			ir.Close()
		}()
		err = ic.respmodReq(svAd, name, ln, ir)
	}()
	return iw, nil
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
