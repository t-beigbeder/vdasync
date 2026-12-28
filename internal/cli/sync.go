package cli

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"runtime/pprof"
	"strings"
	"time"

	"github.com/t-beigbeder/vdasync/config"
	"github.com/t-beigbeder/vdasync/internal/common"
	"github.com/t-beigbeder/vdasync/internal/opelogimpl"
	"github.com/t-beigbeder/vdasync/internal/plugin"
	"github.com/t-beigbeder/vdasync/internal/walker"
	"github.com/t-beigbeder/vdasync/opelog"
)

func makeOplManager(lgr *slog.Logger, oplSto string, path_ string, bckLimit int) (opelog.OpeLogManager, error) {
	if oplSto != "" && oplSto != "aio" && oplSto != "pbf" {
		return nil, fmt.Errorf("operations log storage \"%s\" not (yet) implemented", oplSto)
	}
	if oplSto == "pbf" {
		return opelogimpl.MakePbfManager(lgr, path_, bckLimit)
	}
	return opelogimpl.MakeM2fManager(lgr, path_, bckLimit)
}

func makeOplQueue(lgr *slog.Logger, path_ string) (opelog.Queue, error) {
	if path_ == "" {
		return opelogimpl.NewMemQueue(), nil
	}
	return opelogimpl.MakeVeryLongQueue(lgr, path_, 10000)
}

func RunSyncCli(df *DssaFactory) {
	var (
		oplCmdFlag     = flag.String("oplcmd", "", "operations log command: load,create,update")
		oplNoInvCFlag  = flag.Bool("oplnoinvc", false, "operations log won't check inventory")
		oplNoInvMDFlag = flag.Bool("oplnoimd", false, "operations log won't check inventory metadata on directories")
		oplRtoFlag     = flag.Int64("oplrto", 250, "operations log reset timeout in milliseconds")
		oplRestartFlag = flag.Bool("oplrestart", false, "operations log self restart enabled")
		oplClErrFlag   = flag.Bool("oplclerr", false, "operations log clear errors on (re)start")
		oplKeepCFlag   = flag.Bool("oplkeepc", false, "operations log keep cache on (re)start")
		oplErrRtlFlag  = flag.String("oplertl", "1.67e-2", "operations log errors rate limit")
		oplQPathFlag   = flag.String("oplqp", "", "operations log path for very long queue files")
		sourceFlag     = flag.String("source", "", "source of the command")
		targetFlag     = flag.String("target", "", "target of the command")
		dryRunFlag     = flag.Bool("dryrun", false, "don't run operation, just report actions")
		rmFlag         = flag.Bool("rm", false, "remove files in sync target")
		forceFlag      = flag.Bool("force", false, "force removing read-only files in sync target")
		iirregFlag     = flag.Bool("iirreg", false, "ignore irregular files (sockets, pipes, devices...)")
		noPermFlag     = flag.Bool("noperm", false, "neither check nor set permissions")
		noUgFlag       = flag.Bool("noug", false, "neither check nor set uid and gid")
		noMtimeFlag    = flag.Bool("nomtime", false, "don't set modification time, update if source changed later")
		noMtLinkFlag   = flag.Bool("nomtlink", false, "same as nomtime but only applies to symlinks")
		cProfFlag      = flag.String("cprof", "", "cpu.prof file")
		legacyFlag     = flag.Bool("legacy", false, "won't use operations log algorithm but legacy one, no more maintained")
	)
	cf := CommonFlags()
	svsf := ServicesFlags()
	flag.Parse()
	lgr, err := common.CliLogger("vdasync", *cf.LogLevelFlag, *cf.LogFlag)
	if err != nil {
		common.Fatal(lgr, err)
	}
	if *cProfFlag != "" {
		cpuPf, err := os.Create(*cProfFlag)
		if err != nil {
			common.Fatal(lgr, fmt.Errorf("cprof %s: %v", *cProfFlag, err))
		}
		defer cpuPf.Close()
		if err := pprof.StartCPUProfile(cpuPf); err != nil {
			common.Fatal(lgr, fmt.Errorf("StartCPUProfile: %v", err))
		}
		defer pprof.StopCPUProfile()
	}
	if *cf.VersionFlag {
		fmt.Println(config.GetVersion())
		os.Exit(0)
	}
	outFile, err := common.StdWriter(*cf.OutFlag)
	if err != nil {
		common.Fatal(lgr, fmt.Errorf("output file %s: %v", *cf.OutFlag, err))
	}
	defer outFile.Close()

	if *svsf.ExclFlag != "" && !common.FileExists(*svsf.ExclFlag) {
		common.Fatal(lgr, fmt.Errorf("exclusion file: %s does not exist", *svsf.ExclFlag))
	}
	if *svsf.InclFlag != "" && !common.FileExists(*svsf.InclFlag) {
		common.Fatal(lgr, fmt.Errorf("inclusion file: %s does not exist", *svsf.InclFlag))
	}

	var rps []*plugin.RunningPlugin
	cfg, err := LoadConfig(cf)
	if err != nil {
		common.Fatal(lgr, err)
	}
	if cfg != nil {
		if rps, err = RunPlugins(lgr, cfg, cf); err != nil {
			common.Fatal(lgr, err)
		}
		if len(plugin.Errors(rps)) > 0 {
			lgr.Error("some errors occured in plugins", "errs", plugin.Errors(rps))
			CleanupPlugins(lgr, rps)
			common.Fatal(lgr, errors.New("plugins error(s)"))
		}
		defer CleanupPlugins(lgr, rps)
	}
	sh := MakeSignalHandler(lgr)
	sh.RegisterCleanupFunction(func(lgr *slog.Logger) error {
		CleanupPlugins(lgr, rps)
		return nil
	})

	if *sourceFlag == "" || *targetFlag == "" {
		common.Fatal(lgr, errors.New("source and target must be provided"))
	}

	sDss, sourceRoot, err := GetDssAndRootFor(lgr, cf, cfg, false, *sourceFlag, rps, df, *svsf.SrcRtlFlag)
	if err != nil {
		common.Fatal(lgr, err)
	}
	defer sDss.EndSession()
	tDss, targetRoot, err := GetDssAndRootFor(lgr, cf, cfg, true, *targetFlag, rps, df, *svsf.TgtRtlFlag)
	if err != nil {
		common.Fatal(lgr, err)
	}
	defer tDss.EndSession()

	swo := config.SyncOptionsType{
		Dryrun:       *dryRunFlag,
		Rm:           *rmFlag,
		Force:        *forceFlag,
		IgnoreIrreg:  *iirregFlag,
		Check:        *svsf.CheckFlag,
		CsAlgos:      *svsf.CsalFlag,
		NoPerm:       *noPermFlag,
		NoUserGroup:  *noUgFlag,
		NoMtime:      *noMtimeFlag,
		NoMtLink:     *noMtLinkFlag,
		ExclListPath: *svsf.ExclFlag,
		InclListPath: *svsf.InclFlag,
	}

	if *legacyFlag {
		swk, err := walker.RunSynchronizer(
			lgr, *cf.ConcurrencyFlag,
			&swo,
			sDss, sourceRoot,
			tDss, targetRoot,
		)
		if err != nil {
			common.Fatal(lgr, err)
		}
		syncRes := walker.SyncResult(swk)
		if !*cf.SilentFlag {
			walker.DisplaySyncResult(syncRes, outFile, true, *cf.VerboseFlag)
		} else if *cf.VerboseFlag {
			walker.DisplaySyncResult(syncRes, outFile, true, false)
		}
		time.Sleep(10 * time.Millisecond)
		return
	}

	if *oplCmdFlag == "" {
		// to replace legacy algorithm
		*svsf.OplPathFlag = ""
		*oplCmdFlag = "update"
		*oplNoInvCFlag = true
		*oplErrRtlFlag = ""
		if *svsf.CsvFlag != "" && *svsf.OplExpFlag == "" {
			*svsf.OplExpFlag = "86400:0"
		}

	} else if *svsf.OplPathFlag == "" {
		common.Fatal(lgr, errors.New("oplpath flag is missing"))
	}
	if *oplCmdFlag != "load" && *oplCmdFlag != "create" && *oplCmdFlag != "update" {
		common.Fatal(lgr, errors.New("oplcmd is incorrect"))
	}

	syncPer, syncBck, err := ParsePeriodBackups(*svsf.OplSyncFlag)
	if err != nil {
		common.Fatal(lgr, err)
	}
	expPer, expBck, err := ParsePeriodBackups(*svsf.OplExpFlag)
	if err != nil {
		common.Fatal(lgr, err)
	}
	oplm, err := makeOplManager(lgr, *svsf.OplStoFlag, *svsf.OplPathFlag, syncBck)
	if err != nil {
		common.Fatal(lgr, err)
	}
	oplq, err := makeOplQueue(lgr, *oplQPathFlag)
	if err != nil {
		common.Fatal(lgr, err)
	}
	if *svsf.OplPathFlag == "" {
		if err := oplm.Create(*sourceFlag, *targetFlag); err != nil {
			common.Fatal(lgr, err)
		}
	}
	owo := &config.OpeLogOptionsType{
		SyncOptionsType: swo,
		Goal:            *oplCmdFlag,
		NoInvCheck:      *oplNoInvCFlag,
		NoInvMD:         *oplNoInvMDFlag,
		SyncPeriod:      int64(syncPer),
		ResetMilTimeout: *oplRtoFlag,
		EnableRestart:   *oplRestartFlag,
		ClearErrors:     *oplClErrFlag,
		KeepCached:      *oplKeepCFlag,
		ExpFile:         *svsf.CsvFlag,
		ExpRpt:          *svsf.RptFlag,
		ExpPeriod:       int64(expPer),
		ExpBck:          expBck,
		ExpPSize:        *svsf.CsvPSize,
		PSort:           *svsf.PsortFlag,
		RSort:           *svsf.RsortFlag,
		ErrorRate:       *oplErrRtlFlag,
	}
	opti := &opelog.ToolInformation{
		CmdLine: strings.Join(os.Args, " "),
		Version: config.GetVersion(),
	}
	ow := opelogimpl.NewOplWalker(
		lgr, *cf.ConcurrencyFlag, oplq, oplm,
		opti, owo,
		sDss, tDss,
		sourceRoot, targetRoot,
		*svsf.OplSesFlag, *svsf.OplInvFlag,
	)
	ow.SetSourceAndTarget(*sourceFlag, *targetFlag)
	sh.RegisterCleanupFunction(func(lgr *slog.Logger) error {
		return ow.Shutdown(lgr)
	})
	if err = ow.Run(); err != nil {
		common.Fatal(lgr, err)
	}
	if *svsf.OplPathFlag == "" {
		if *cf.VerboseFlag {
			if err := oplm.Open(true); err != nil {
				common.Fatal(lgr, err)
			}
			if err := opelogimpl.CliOutput(lgr, oplm, outFile, "auto", *svsf.PsortFlag || *svsf.RsortFlag, *svsf.RsortFlag); err != nil {
				if !*cf.SilentFlag {
					fmt.Fprintf(outFile, "%s\n", ow.ToolInfo().ExecSummary)
				}
				common.Fatal(lgr, err)
			}
		}
		if !*cf.SilentFlag {
			if _, err := fmt.Fprintf(outFile, "%s\n", ow.ToolInfo().ExecSummary); err != nil {
				common.Fatal(lgr, err)
			}
		}
	}
}
