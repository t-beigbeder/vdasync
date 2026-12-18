package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/t-beigbeder/vdasync/config"
	"github.com/t-beigbeder/vdasync/dssa"
	"github.com/t-beigbeder/vdasync/internal/common"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/encrypted"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/grpcclient"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/localfiles"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/proxy"
	"github.com/t-beigbeder/vdasync/internal/opelogimpl"
	"github.com/t-beigbeder/vdasync/internal/plugin"
	"github.com/t-beigbeder/vdasync/internal/remote"
	"github.com/t-beigbeder/vdasync/internal/walker"
	"github.com/t-beigbeder/vdasync/opegrpc"
	"github.com/t-beigbeder/vdasync/opelog"
	"google.golang.org/grpc"
)

func RunPlugins(lgr *slog.Logger, cliCfg *config.CliConfig, cf *CommonFlagsType) ([]*plugin.RunningPlugin, error) {
	tab := func(cfg *config.PluginsOptionsType) ([]string, grpc.DialOption, error) {
		dop, err := GetClientPluginTls(cf, cfg)
		if err != nil {
			return nil, nil, err
		}
		return GetPluginTlsOpts(cf, cfg), dop, err
	}
	rps, err := plugin.RunCliConfig(lgr, cliCfg, tab)
	if err != nil {
		return nil, err
	}
	return rps, nil
}

func CleanupPlugins(lgr *slog.Logger, rps []*plugin.RunningPlugin) {
	lgr.Info("CleanUp: plugins Shutdown")
	plugin.Shutdown(rps)
	lgr.Info("CleanUp: plugins WaitFor")
	plugin.WaitFor(rps)
	for _, rp := range rps {
		if rp.Err != nil {
			lgr.Error("main: plugin error", "error", rp.Err)
		}
	}
}

func getNativeDssAndRootFor(
	lgr *slog.Logger, cf *CommonFlagsType, cfg *config.CliConfig,
	isTarget bool, url string,
	rps []*plugin.RunningPlugin, makeNewSession bool,
	df *DssaFactory,
) (dss dssa.Dssa, root string, err error) {
	var (
		pName string
		host  string
		port  int
	)
	sot := "source"
	if isTarget {
		sot = "target"
	}
	pName, host, port, root, err = ParseUrl(url)
	if err != nil {
		return
	}
	if pName == "" && host == "" && port == 0 {
		dss = localfiles.MakeLocalFilesDssa()
		err = dss.NewSession()
		return
	}
	if pName != "" && pName[0:1] == "_" {
		if host != "" || port != 0 {
			err = fmt.Errorf("%s: url %s: underscore prefixed dss doesn't support host/port", sot, url)
			return
		}
		sfs, args := config.SftpServer(cfg, pName[1:])
		if sfs == nil || df == nil {
			err = fmt.Errorf("%s: url %s: unknown dss prefix %s", sot, url, pName)
			return
		}
		lgr.Debug("DoGetDssAndRootFor: DssaFactory.Make", "sfs", sfs, "args", args)
		if dss, err = df.Make("sftp", args...); err != nil {
			return
		}
		err = dss.NewSession()
		return
	}
	if pName != "" {
		rp := plugin.PluginFor(pName, rps)
		if rp == nil {
			err = fmt.Errorf("%s: url %s: unknown plugin %s", sot, url, pName)
			return
		}
		dss = grpcclient.MakeGrpcClient(lgr, context.Background(), rp.Client)
		if err = dss.NewSession(); err != nil {
			return
		}
		return
	}
	vs := config.VdaServer(cfg, host, port)
	copt, err := GetClientServerTls(cf, vs)
	if err != nil {
		return
	}
	address := fmt.Sprintf("%s:%d", host, port)
	cli, err := remote.CheckServerReadiness(address, copt)
	if err != nil {
		return
	}
	dss = grpcclient.MakeGrpcClient(lgr, context.Background(), cli)
	if !makeNewSession {
		return
	}
	if err = dss.NewSession(); err != nil {
		return
	}
	return
}

func DoGetDssAndRootFor(
	lgr *slog.Logger, cf *CommonFlagsType, cfg *config.CliConfig,
	isTarget bool, url string,
	rps []*plugin.RunningPlugin, makeNewSession bool,
	df *DssaFactory,
) (dss dssa.Dssa, root string, err error) {
	if dss, root, err = getNativeDssAndRootFor(lgr, cf, cfg, isTarget, url, rps, makeNewSession, df); err != nil {
		return
	}
	return
}

func GetDssAndRootFor(
	lgr *slog.Logger, cf *CommonFlagsType, cfg *config.CliConfig,
	isTarget bool, url string,
	rps []*plugin.RunningPlugin,
	df *DssaFactory,
	rtlFlag string,
) (dss dssa.Dssa, root string, err error) {
	var evr, bdw float64
	if evr, bdw, err = common.ParseEvBdwbRates(rtlFlag); err != nil {
		return
	}
	if dss, root, err = DoGetDssAndRootFor(lgr, cf, cfg, isTarget, url, rps, true, df); err != nil {
		return
	}
	if ls, ok := dss.(common.LgrSetter); ok {
		if ls.GetLgr() == nil {
			ls.SetLgr(lgr)
		}
	}
	if rtlFlag != "" {
		dss = proxy.MakeRateLimitedDss(lgr.With("isTarget", isTarget), dss, evr, bdw)
	}
	return
}

func GetGrpcClient(lgr *slog.Logger, cf *CommonFlagsType, host string, port int) (dssa.Dssa, error) {
	vs := config.VdaServer(&config.CliConfig{}, host, port)
	copt, err := GetClientServerTls(cf, vs)
	if err != nil {
		return nil, err
	}
	address := fmt.Sprintf("%s:%d", host, port)
	cli, err := remote.CheckServerReadiness(address, copt)
	if err != nil {
		return nil, err
	}
	dss := grpcclient.MakeGrpcClient(lgr, context.Background(), cli)
	if err = dss.NewSession(); err != nil {
		return nil, err
	}
	return dss, nil
}

type ServiceCtx struct {
	Cmd         string
	Dss         dssa.Dssa
	Root        string
	IsRecur     bool
	IsCheck     bool
	IsStat      bool
	IsRepair    bool
	CsAlgos     string
	IsSorted    bool
	IsTSorted   bool
	IsNoOwn     bool
	EncIds      []string
	EncRecs     []string
	TrustRecs   []string
	Latency     string
	Count       int
	Size        int
	Concurrency int
	OplPath     string
	OplSto      string
	OplSes      string
	OplInv      string
	ExpFile     string
	ExpRpt      string
	ExpPSize    int
	Psort       bool
	Rsort       bool
	SrcRoot     string
	TgtRoot     string
	BrDir       string
	Lgr         *slog.Logger
	OutFile     io.Writer
}

func DoService(sc *ServiceCtx) error {
	switch sc.Cmd {
	case "list":
		return doList(sc)
	case "mkdir":
		return doMkdir(sc)
	case "trust":
		return doTrust(sc)
	case "untrust":
		return doUnTrust(sc)
	case "latency":
		return doLatency(sc)
	case "ftgen":
		return doFtGen(sc)
	case "oplcreate":
		return doOplCreate(sc)
	case "oplupdate":
		return doOplUpdate(sc)
	case "oplexp":
		return doOplExp(sc)
	case "opldmi":
		return doOplDmi(sc)
	case "oplimpi":
		return doOplImpi(sc)
	case "oplexpi":
		return doOplExpi(sc)
	case "oplbck":
		return doOplBackup(sc)
	case "oplrst":
		return doOplRestore(sc)
	case "version":
		return doVersion(sc)
	case "shutdown":
		return doShutdown(sc)
	case "interactive":
		return doInteractive(sc)
	default:
		return fmt.Errorf("unknown command: %s", sc.Cmd)
	}
}

func doList(sc *ServiceCtx, args ...string) error {
	rs := map[string]*walker.DoerEntryStatus{}
	arg := sc.Root
	if len(args) > 0 {
		arg = path.Join(arg, args[0])
	}
	if !sc.IsRecur {
		des, err := sc.Dss.List(arg)
		if err != nil {
			return err
		}
		for _, de := range des {
			cs := ""
			if sc.IsCheck && !de.IsDir && !de.IsSymLink {
				cs, err = sc.Dss.Checksum(sc.CsAlgos, de.Path)
				if err != nil {
					return err
				}
			}
			rs[de.Path] = &walker.DoerEntryStatus{DataEntry: de, Checksum: cs}
		}
	} else {
		du, err := time.ParseDuration(sc.Latency)
		if err != nil {
			return err
		}
		wk, err := walker.RecListCs(sc.Lgr, sc.Concurrency, sc.Dss, arg, "dss", sc.IsCheck, sc.CsAlgos, sc.IsStat, du)
		if err != nil {
			return err
		}
		rs = walker.DoerResult(wk)
	}
	rss := []*walker.DoerEntryStatus{}
	for _, doerEs := range rs {
		if sc.IsSorted || sc.IsTSorted {
			rss = append(rss, doerEs)
		} else {
			sc.OutFile.Write([]byte(common.DataEntryList(doerEs.DataEntry, sc.IsNoOwn, doerEs.Checksum) + "\n"))
		}
	}
	if sc.IsSorted {
		slices.SortFunc(rss, func(a, b *walker.DoerEntryStatus) int {
			return strings.Compare(a.DataEntry.Path, b.DataEntry.Path)
		})
	} else if sc.IsTSorted {
		slices.SortFunc(rss, func(a, b *walker.DoerEntryStatus) int {
			i := a.DataEntry.Mtime - b.DataEntry.Mtime
			if i != 0 {
				return int(i)
			}
			return strings.Compare(a.DataEntry.Path, b.DataEntry.Path)
		})
	} else {
		return nil
	}
	for _, doerEs := range rss {
		sc.OutFile.Write([]byte(common.DataEntryList(doerEs.DataEntry, sc.IsNoOwn, doerEs.Checksum) + "\n"))
	}
	return nil
}

func doMkdir(sc *ServiceCtx, args ...string) error {
	arg := sc.Root
	if len(args) > 0 {
		arg = path.Join(arg, args[0])
	}
	if !sc.IsRecur {
		return sc.Dss.Mkdir(&dssa.DataEntry{Path: arg, UserRights: dssa.Rights{Read: true, Write: true, Execute: true}})
	}
	return common.MakeParents(sc.Dss, arg)
}

func doRemove(sc *ServiceCtx, args ...string) error {
	arg := sc.Root
	if len(args) > 0 {
		arg = path.Join(arg, args[0])
	}
	if !sc.IsRecur {
		return sc.Dss.Rm(arg)
	}
	de, err := sc.Dss.Stat(arg)
	if err != nil {
		return err
	}
	rmWk := walker.NewRecursiveRemover(sc.Lgr, sc.Concurrency, sc.Dss, arg, "interactive", false)
	return rmWk.Run(de)
}

func doTouch(sc *ServiceCtx, args ...string) error {
	arg := sc.Root
	if len(args) > 0 {
		arg = path.Join(arg, args[0])
	}
	wc, err := sc.Dss.GetWriteCloser(arg)
	if err != nil {
		return err
	}
	defer wc.Close()
	wc.Write([]byte(""))
	return nil
}

func doTrust(sc *ServiceCtx) error {
	gc, isGc := sc.Dss.(grpcclient.GrpcClient)
	if !isGc {
		return fmt.Errorf("dss type %T is not a gRPC client", sc.Dss)
	}
	if sc.EncIds == nil {
		return errors.New("doTrust: no ageeidf")
	}
	if sc.EncRecs == nil {
		return errors.New("doTrust: no ageerecf")
	}
	if sc.TrustRecs == nil {
		return errors.New("doTrust: no agetrecf")
	}
	idss, err := common.AgeEncryptMsg([]byte(strings.Join(sc.EncIds, ",")), sc.TrustRecs...)
	if err != nil {
		return fmt.Errorf("doTrust: encrypting ageeids failed: %v", err)
	}
	bgCtx := context.Background()
	_, err = gc.GetClient().SetValue(bgCtx, &opegrpc.KeyVal{Key: encrypted.KeyIds, Val: idss})
	if err != nil {
		return fmt.Errorf("doTrust: SetValue identities failed %v", err)
	}

	_, err = gc.GetClient().SetValue(bgCtx,
		&opegrpc.KeyVal{Key: encrypted.KeyRecs, Val: []byte(strings.Join(sc.EncRecs, ","))})
	if err != nil {
		return fmt.Errorf("doTrust: SetValue recipients failed %v", err)
	}

	openOrRepair := encrypted.KeyOpen
	if sc.IsRepair {
		openOrRepair = encrypted.KeyRepair
	}
	_, err = gc.GetClient().SetValue(bgCtx,
		&opegrpc.KeyVal{Key: openOrRepair})
	if err != nil {
		return fmt.Errorf("doTrust: SetValue %s failed %v", openOrRepair, err)
	}
	return nil
}

func doUnTrust(sc *ServiceCtx) error {
	gc, isGc := sc.Dss.(grpcclient.GrpcClient)
	if !isGc {
		return fmt.Errorf("dss type %T is not a gRPC client", sc.Dss)
	}
	bgCtx := context.Background()
	_, err := gc.GetClient().SetValue(bgCtx,
		&opegrpc.KeyVal{Key: encrypted.KeyClose})
	if err != nil {
		return fmt.Errorf("doTrust: SetValue close failed %v", err)
	}
	return nil
}

func doLatency(sc *ServiceCtx) error {
	gc, underIsGc := sc.Dss.(grpcclient.GrpcClient)
	if !underIsGc {
		return fmt.Errorf("dss type %T is not a gRPC client", sc.Dss)
	}
	var wg sync.WaitGroup
	var limiter chan bool
	if sc.Concurrency > 0 {
		limiter = make(chan bool, sc.Concurrency)
	}
	for i := 0; i < sc.Count; i++ {
		var err error
		if sc.Concurrency <= 0 {
			_, err = gc.GetClient().Latency(context.Background(), &opegrpc.Value{Value: sc.Latency})
		} else {
			limiter <- true
			wg.Add(1)
			go func() {
				gc.GetClient().Latency(context.Background(), &opegrpc.Value{Value: sc.Latency})
				_ = <-limiter
				wg.Done()
			}()
		}
		if err != nil {
			return fmt.Errorf("doLatency: %v", err)
		}
	}
	wg.Wait()
	return nil
}

func doFtGen(sc *ServiceCtx) error {
	common.SetTestEnv("OTVL_TEST_FT_LNK", "10000")
	return common.FileTreeGenerate(sc.Root, sc.Count/1000+1, sc.Count, 3, sc.Size, false, sc.Concurrency)
}

func doOplCreate(sc *ServiceCtx) error {
	if sc.OplPath == "" {
		return errors.New("doOplCreate: no oplpath")
	}
	if sc.SrcRoot == "" {
		return errors.New("doOplCreate: no sroot")
	}
	if sc.TgtRoot == "" {
		return errors.New("doOplCreate: no troot")
	}
	oplm, err := makeOplManager(sc.Lgr, sc.OplSto, sc.OplPath, 0)
	if err != nil {
		return err
	}
	if err = oplm.Create(sc.SrcRoot, sc.TgtRoot); err != nil {
		return err
	}
	if err = oplm.Open(false); err != nil {
		return err
	}
	defer oplm.Close()
	if sc.OplSes != "" {
		if _, err = oplm.AddSession(sc.OplSes, &opelog.SessionInfo{}); err != nil {
			return err
		}
	}
	if sc.OplInv != "" {
		if _, err = oplm.AddSession(sc.OplInv, &opelog.SessionInfo{IsInventory: true}); err != nil {
			return err
		}
	}
	if err = oplm.Close(); err != nil {
		return err
	}
	return nil
}

func doOplUpdate(sc *ServiceCtx) error {
	if sc.OplPath == "" {
		return errors.New("doOplUpdate: no oplpath")
	}
	oplm, err := makeOplManager(sc.Lgr, sc.OplSto, sc.OplPath, 0)
	if err != nil {
		return err
	}
	if err = oplm.Open(false); err != nil {
		return err
	}
	defer oplm.Close()
	if sc.OplSes != "" {
		if _, err = oplm.AddSession(sc.OplSes, &opelog.SessionInfo{}); err != nil {
			return err
		}
	}
	if sc.OplInv != "" {
		if _, err = oplm.AddSession(sc.OplInv, &opelog.SessionInfo{IsInventory: true}); err != nil {
			return err
		}
	}
	if err = oplm.Close(); err != nil {
		return err
	}
	return nil
}

func doOplExp(sc *ServiceCtx) error {
	if sc.OplPath == "" {
		return errors.New("doOplExp: no oplpath")
	}
	if sc.ExpFile == "" {
		return errors.New("doOplExp: no csv")
	}
	rpt := opelogimpl.RPT_SYNTHETIC
	if sc.ExpRpt == "full" {
		rpt = opelogimpl.RPT_FULL
	} else if sc.ExpRpt != "synth" {
		return fmt.Errorf("doOplExp: unknown owrpt %s", sc.ExpRpt)
	}
	oplm, err := makeOplManager(sc.Lgr, sc.OplSto, sc.OplPath, 0)
	if err != nil {
		return err
	}
	if err = oplm.Open(true); err != nil {
		return err
	}
	defer oplm.Close()
	ti := &opelog.ToolInformation{}
	if ses := oplm.GetOlm().Session(sc.OplSes); ses != nil {
		if len(ses.ToolInfoList) > 0 {
			ti = ses.ToolInfoList[len(ses.ToolInfoList)-1]
		}
	}
	if err := opelogimpl.OplCsvExport(
		sc.Lgr, oplm, sc.ExpFile, rpt, sc.OplInv, sc.OplSes,
		&opelogimpl.RptConfig{ToolInfo: ti, IsSorted: sc.Psort, PartsSize: sc.ExpPSize, IsReverse: sc.Rsort},
	); err != nil {

		return err
	}
	return nil
}

func doOplDmi(sc *ServiceCtx) error {
	if sc.OplPath == "" {
		return errors.New("doOplDmi: no oplpath")
	}
	oplm, err := makeOplManager(sc.Lgr, sc.OplSto, sc.OplPath, 0)
	if err != nil {
		return err
	}
	if err = oplm.Open(true); err != nil {
		return err
	}
	defer oplm.Close()
	olm := oplm.GetOlm()
	sc.OutFile.Write([]byte(olm.String()))
	return nil
}

func doOplImpi(sc *ServiceCtx) error {
	if sc.OplPath == "" {
		return errors.New("doOplDmi: no oplpath")
	}
	if sc.ExpFile == "" {
		return errors.New("doOplImpi: no csv")
	}
	if sc.OplInv == "" {
		return errors.New("doOplImpi: no oplinv")
	}
	oplm, err := makeOplManager(sc.Lgr, sc.OplSto, sc.OplPath, 0)
	if err != nil {
		return err
	}
	if err = oplm.Open(false); err != nil {
		return err
	}
	defer oplm.Close()
	si := oplm.GetOlm().Session(sc.OplInv)
	if si == nil || !si.IsInventory {
		return fmt.Errorf("doOplImpi: no such inventory: %s", sc.OplInv)
	}
	if err := opelogimpl.InventoryCsvImport(
		sc.Lgr, oplm, si.ReferenceTime, sc.ExpFile, sc.CsAlgos); err != nil {

		return err
	}
	if err := oplm.Close(); err != nil {
		return err
	}
	return nil
}

func doOplExpi(sc *ServiceCtx) error {
	if sc.Root == "" {
		return errors.New("doOplExpi: no dss no root")
	}
	if sc.ExpFile == "" {
		return errors.New("doOplExpi: no csv")
	}
	if err := opelogimpl.InventoryCsvExport(sc.Root, sc.ExpFile, sc.CsAlgos); err != nil {
		return err
	}
	return nil
}

func doOplBackup(sc *ServiceCtx) error {
	if sc.BrDir == "" {
		return errors.New("doOplBackup: no brdir")
	}
	if sc.OplPath == "" {
		return errors.New("doOplDmi: no oplpath")
	}
	oplm, err := makeOplManager(sc.Lgr, sc.OplSto, sc.OplPath, 0)
	if err != nil {
		return err
	}
	opbm, ok := oplm.(opelogimpl.PbfManager)
	if !ok {
		return fmt.Errorf("cannot backup opl type %s", opbm.GetOlm().StoreType)
	}
	if err = opbm.Open(true); err != nil {
		return err
	}
	defer opbm.Close()
	if err = opbm.Backup(sc.BrDir, 100000); err != nil {
		return err
	}
	return nil
}

func doOplRestore(sc *ServiceCtx) error {
	if sc.BrDir == "" {
		return errors.New("doOplRestore: no brdir")
	}
	if sc.OplPath == "" {
		return errors.New("doOplDmi: no oplpath")
	}
	oplm, err := makeOplManager(sc.Lgr, sc.OplSto, sc.OplPath, 0)
	if err != nil {
		return err
	}
	opbm, ok := oplm.(opelogimpl.PbfManager)
	if !ok {
		return fmt.Errorf("cannot restore opl type %s", sc.OplSto)
	}
	if err = opbm.Restore(sc.BrDir); err != nil {
		return err
	}
	return nil
}

func doVersion(sc *ServiceCtx) error {
	gc, underIsGc := sc.Dss.(grpcclient.GrpcClient)
	if !underIsGc {
		return fmt.Errorf("dss type %T is not a gRPC client", sc.Dss)
	}
	v, err := gc.GetClient().Version(context.Background(), &opegrpc.Empty{})
	if err != nil {
		return fmt.Errorf("doVersion: %v", err)
	}
	fmt.Println(v.Value)
	return nil
}

func doShutdown(sc *ServiceCtx) error {
	gc, underIsGc := sc.Dss.(grpcclient.GrpcClient)
	if !underIsGc {
		return fmt.Errorf("dss type %T is not a gRPC client", sc.Dss)
	}
	_, err := gc.GetClient().Shutdown(context.Background(), &opegrpc.Value{Value: "100ms"})
	if err != nil {
		return fmt.Errorf("doShutdown: %v", err)
	}
	return nil
}

func doInteractive(sc *ServiceCtx) error {
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Print("-> ")
	for scanner.Scan() {
		words := strings.Fields(scanner.Text())
		if len(words) == 0 {
			fmt.Print("-> ")
			continue
		}
		args := []string{}
		if len(words) > 1 {
			args = append(args, words[1])
		}
		switch words[0] {
		case "list":
			if err := doList(sc, args...); err != nil {
				fmt.Fprintf(os.Stderr, "list: %v\n", err)
			}
		case "mkdir":
			if err := doMkdir(sc, args...); err != nil {
				fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
			}
		case "remove":
			if err := doRemove(sc, args...); err != nil {
				fmt.Fprintf(os.Stderr, "remove: %v\n", err)
			}
		case "touch":
			if err := doTouch(sc, args...); err != nil {
				fmt.Fprintf(os.Stderr, "touch: %v\n", err)
			}
		case "exit":
			fmt.Fprintf(os.Stderr, "exiting without clean up\n")
			os.Exit(0)
		default:
			fmt.Fprintf(os.Stderr, "unknown command %s\n", words[0])
		}
		fmt.Print("-> ")
	}
	return scanner.Err()
}

type DssaFactory struct {
	makers map[string]dssa.DssaMaker
}

func (df *DssaFactory) Register(type_ string, maker dssa.DssaMaker) {
	if df.makers == nil {
		df.makers = map[string]dssa.DssaMaker{}
	}
	df.makers[type_] = maker
}

func (df *DssaFactory) Make(type_ string, args ...any) (dssa.Dssa, error) {
	maker, ok := df.makers[type_]
	if !ok {
		return nil, fmt.Errorf("DssaFactory.Make: unknown type %s", type_)
	}
	return maker.MakeDssa(args...)
}
