package icapsftp

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	icapclient "github.com/t-beigbeder/icap-client"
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
		Proto:      "HTTP/1.0",
		ProtoMajor: 1,
		ProtoMinor: 0,
		Header: http.Header{
			"Content-Type":   []string{"plain/text"},
			"Content-Length": []string{"19"},
		},
		ContentLength: 19,
		Body:          io.NopCloser(strings.NewReader("This is a GOOD FILE")),
	}
	req, err := icapclient.NewRequest(t.Context(), icapclient.MethodRESPMOD, serverAddr, httpReq, httpResp)
	require.NoError(t, err)
	client, err := icapclient.NewClient()
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)
	_t := resp
	_ = _t
}

func TestFileAgainstCIcapServer(t *testing.T) {
	t.Skip("interactive with test server")
	fn := "../../../tmp/exp-virus.csv"
	// fn = "../../../tmp/virus.zip"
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
		Proto:      "HTTP/1.0",
		ProtoMajor: 1,
		ProtoMinor: 0,
		Header: http.Header{
			"Content-Type":   []string{"application/octet-stream"},
			"Content-Length": []string{fmt.Sprintf("%d", fi.Size())},
		},
		ContentLength: fi.Size(),
		Body:          inf,
	}
	req, err := icapclient.NewRequest(t.Context(), icapclient.MethodRESPMOD, serverAddr, httpReq, httpResp)
	require.NoError(t, err)
	client, err := icapclient.NewClient()
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)

	lgr := common.DbgLogger()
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
	// t.Skip("interactive with test server")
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