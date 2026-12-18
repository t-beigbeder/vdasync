package icapsftp

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"code.waarp.fr/lib/icap"
	"github.com/t-beigbeder/vdasync/internal/common"
)

type vdaIcapcClient struct {
	lgr    *slog.Logger
	svAds  chan string // "icap://127.0.0.1:1344/avscan"
	ageRec string
	ageId  string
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
	GetAgeRec() string
	GetAgeId() string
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
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header: http.Header{
			"Content-Type":   []string{"application/octet-stream"},
			"Content-Length": []string{fmt.Sprintf("%d", ln)},
		},
		ContentLength: ln,
		Body:          rc,
		Request:       httpReq,
	}
	req, err := icap.NewRespModRequest(svAd, httpResp, icap.NoPreview)
	if err != nil {
		return err
	}
	req.Header.Set("Host", svAd)
	req.Header.Set("Allow", "204")
	client := &icap.Client{}
	resp, err := client.Do(context.Background(), req)
	if err != nil {
		return err
	}
	sc := resp.StatusCode
	xvfp := resp.Header.Get("X-Violations-Found")
	xvfs := resp.Header.Get("X-Violation-Found")
	xif := resp.Header.Get("X-Infection-Found")
	ic.lgr.Debug("respmodReq", "sc", sc, "xvfp", xvfp, "xvfs", xvfs, "xif", xif)
	if xvfp != "" || xvfs != "" || xif != "" {
		return fmt.Errorf(
			"respmodReq X-Violations-Found %s X-Violation-Found %s X-Infection-Found %s",
			xvfp, xvfs, xif)
	}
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
			cErr := ir.Close()
			if err == nil {
				err = cErr
			}
			ic.lgr.Debug("vdaIcapcClient.GetLenWriteCloser", "err", err)
			iw.readIsDone <- err
		}()
		err = ic.respmodReq(svAd, name, ln, ir)
		ic.lgr.Debug("vdaIcapcClient: respmodReq", "err", err)
	}()
	return iw, nil
}

// GetAgeRec implements [VdaIcapClient].
func (ic *vdaIcapcClient) GetAgeRec() string {
	return ic.ageRec
}

// GetAgeId implements [VdaIcapClient].
func (ic *vdaIcapcClient) GetAgeId() string {
	return ic.ageId
}

func MakeVdaIcapClient(
	lgr *slog.Logger,
	serversAddrs []string,
) (VdaIcapClient, error) {
	if lgr == nil {
		lgr = common.GetNullLogger()
	}
	ageRec, ageId, err := common.AgeNewKeyPair()
	if err != nil {
		return nil, err
	}
	svAds := make(chan string, len(serversAddrs))
	for _, serversAddr := range serversAddrs {
		svAds <- serversAddr
	}
	return &vdaIcapcClient{
		lgr: lgr, svAds: svAds,
		ageRec: ageRec, ageId: ageId,
	}, nil
}
