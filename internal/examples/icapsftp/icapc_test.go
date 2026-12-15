package icapsftp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"testing"

	"code.waarp.fr/lib/icap"
	"github.com/stretchr/testify/require"
	"github.com/t-beigbeder/vdasync/internal/common"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/sftpc"
	"github.com/t-beigbeder/vdasync/internal/sftputil"
)

func TestTextAgainstCIcapServer(t *testing.T) {
	t.Skip("interactive with test server")
	serverAddr := "icap://127.0.0.1:1344/avscan"
	httpReq, err := http.NewRequest(http.MethodGet, "http://someurl.com", nil)
	require.NoError(t, err)
	httpResp := &http.Response{
		Status:     "200 OK",
		StatusCode: http.StatusOK,
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header: http.Header{
			"Content-Type":   []string{"plain/text"},
			"Content-Length": []string{"19"},
		},
		ContentLength: 19,
		Body:          io.NopCloser(strings.NewReader("This is a GOOD FILE")),
		Request:       httpReq,
	}
	icapRequest, err := icap.NewRespModRequest(serverAddr, httpResp, icap.NoPreview)
	require.NoError(t, err)
	icapRequest.Header.Set("Host", "127.0.0.1:1344")
	icapRequest.Header.Set("Allow", "204")

	ic := &icap.Client{}
	lgr := common.DbgLogger()
	lgr.Debug("TestTextAgainstCIcapServer", "Do", true)
	resp, err := ic.Do(context.Background(), icapRequest)
	require.NoError(t, err)

	sc := resp.StatusCode
	xvfp := resp.Header.Get("X-Violations-Found")
	xvfs := resp.Header.Get("X-Violation-Found")
	xif := resp.Header.Get("X-Infection-Found")
	lgr.Debug("TestTextAgainstCIcapServer", "sc", sc, "xvfp", xvfp, "xvfs", xvfs, "xif", xif)
	lgr.Info("TestTextAgainstCIcapServer", "sc", sc, "xvfp", xvfp, "xvfs", xvfs, "xif", xif)
}

func TestFileAgainstCIcapServer(t *testing.T) {
	t.Skip("interactive with test server")
	fn := "../../../tmp/exp-virus.csv"
	// fn = "../../../tmp/virus.zip"
	// fn = "../../../tmp/basicConfig.yaml"
	inf, err := os.Open(fn)
	require.NoError(t, err)
	fi, err := inf.Stat()
	require.NoError(t, err)
	serverAddr := "icap://127.0.0.1:1344/avscan"
	httpReq, err := http.NewRequest(http.MethodGet, "http://someurl.com", nil)
	require.NoError(t, err)
	httpResp := &http.Response{
		Status:     "200 OK",
		StatusCode: http.StatusOK,
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header: http.Header{
			"Content-Type":   []string{"application/octet-stream"},
			"Content-Length": []string{fmt.Sprintf("%d", fi.Size())},
		},
		ContentLength: fi.Size(),
		Body:          inf,
		Request:       httpReq,
	}
	icapRequest, err := icap.NewRespModRequest(serverAddr, httpResp, icap.NoPreview)
	require.NoError(t, err)
	icapRequest.Header.Set("Host", "127.0.0.1:1344")
	icapRequest.Header.Set("Allow", "204")

	ic := &icap.Client{}
	lgr := common.DbgLogger()
	lgr.Debug("TestFileAgainstCIcapServer", "Do", true)
	resp, err := ic.Do(context.Background(), icapRequest)
	require.NoError(t, err)

	sc := resp.StatusCode
	xvfp := resp.Header.Get("X-Violations-Found")
	xvfs := resp.Header.Get("X-Violation-Found")
	xif := resp.Header.Get("X-Infection-Found")
	lgr.Debug("TestFileAgainstCIcapServer", "sc", sc, "xvfp", xvfp, "xvfs", xvfs, "xif", xif)
	lgr.Info("TestFileAgainstCIcapServer", "sc", sc, "xvfp", xvfp, "xvfs", xvfs, "xif", xif)
}

func TestVdaIcapClientBase(t *testing.T) {
	lgr := common.DbgLogger()
	t.Skip("interactive with test server")
	fn := "../../../tmp/exp-virus.csv"
	// fn = "../../../tmp/virus.zip"
	// fn = "../../../tmp/basicConfig.yaml"
	inf, err := os.Open(fn)
	require.NoError(t, err)
	fi, err := inf.Stat()
	require.NoError(t, err)

	ic, err := MakeVdaIcapClient(lgr, []string{"icap://127.0.0.1:1344/avscan"})
	require.NoError(t, err)
	wc, err := ic.GetLenWriteCloser(fn, fi.Size())
	require.NoError(t, err)
	ln, err := io.Copy(wc, inf)
	require.NoError(t, err)
	require.Equal(t, fi.Size(), ln)
	err = wc.Close()
	require.NoError(t, err)
}

func TestIcapSftpDssa(t *testing.T) {
	t.Skip("interactive with test server")
	user, address, identity, root := sftpc.GetSftpEnv()
	lgr := common.DbgLogger()
	icsDss, err := MakeIcapSftpDssa(
		lgr,
		user, address, identity, root, 0, sftputil.GetSftpClient, "",
		&IcapSftpOptions{ServersAddrs: []string{"icap://127.0.0.1:1344/avscan"}},
	)
	require.NoError(t, err)
	des, err := icsDss.List("/")
	require.NoError(t, err)
	_ = des

	tds := t.TempDir()
	fns := path.Join(tds, "TestIcapSftpDssa.dat")
	err = common.MakeTextTestFile(fns, 66666)
	require.NoError(t, err)
	rr, err := os.Open(fns)
	require.NoError(t, err)
	defer rr.Close()
	wr, err := icsDss.GetLenWriteCloser("TestIcapSftpDssa.dat", 66666)
	require.NoError(t, err)
	defer wr.Close()
	ln, err := io.Copy(wr, rr)
	require.NoError(t, err)
	require.Equal(t, int64(66666), ln)
}
