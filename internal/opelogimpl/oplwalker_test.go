package opelogimpl

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/t-beigbeder/vdasync/config"
	"github.com/t-beigbeder/vdasync/dssa"
	"github.com/t-beigbeder/vdasync/internal/common"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/localfiles"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/proxy"
	"github.com/t-beigbeder/vdasync/internal/walker"
	"github.com/t-beigbeder/vdasync/opelog"
)

type owTest struct {
	t                  *testing.T
	label              string
	ctx                string
	unSkipped          bool
	lgr                *slog.Logger
	ftgen              func(root string, owt *owTest) error
	ftupd              func(root string, owt *owTest) error
	conc               int
	oplTi              *opelog.ToolInformation
	owo                *config.OpeLogOptionsType
	oplm               opelog.OpeLogManager
	oplq               opelog.Queue
	session1           string
	session2           string
	inventory          string
	hasPbfOplm         bool
	hasVlq             bool
	hasPreDryrun       bool
	hasLoadInv         bool
	hasNoExpCsv        bool
	hasNoRm            bool
	hasNoCheck         bool
	exclRegs           []string
	restartCb          func(phase string, count int) bool
	rsyncVerif         bool
	hasNoPhase2        bool
	hasNoExpCsv2       bool
	allowReadPhase2    bool
	allowRemovePhase2  bool
	hasNoPhase4        bool
	hasNoExpCsv4       bool
	allowReadPhase4    bool
	allowRemovePhase4  bool
	csvName            string
	std, ltd, ttd, ctd string
	noGenSDs, noGenTDs bool
	sDss, tDss         dssa.Dssa
	sIoeOpts           *proxy.IoErrOpts
	tIoeOpts           *proxy.IoErrOpts
	noTestMarsh        bool
	specialInterest    []string
	speIntPhase        string
	custoTest          func(*owTest) error
	// custom tests random properties if needed
	ctDict   map[string]string
	deferred func()
}

var ftGenTiny = func(root string, owt *owTest) error {
	return common.FileTreeGenerate(root, 5, 20, 1, 1024, false, 2)
}

var ftGenSmall = func(root string, owt *owTest) error {
	return common.FileTreeGenerate(root, 20, 600, 2, 1024, false, 2)
}

var ftGenMedium = func(root string, owt *owTest) error {
	return common.FileTreeGenerate(root, 100, 3000, 2, 4096, false, 2)
}

var ftGenAugTiny = func(root string, owt *owTest) error {
	_, _, err := walker.PrepareAugmentedTestFilesTree(root, 5, 20, 16, 1024)
	return err
}

var ftUpdAugTiny = func(root string, owt *owTest) error {
	_, _, err := walker.UpdateAugmentedTestFilesTree(root, 3, 7, 2, 1027)
	return err
}

var ftUpdAugTinyAfterSec = func(root string, owt *owTest) error {
	time.Sleep(time.Second)
	_, _, err := walker.UpdateAugmentedTestFilesTree(root, 3, 7, 2, 1027)
	return err
}

var ftGenIrregTiny = func(root string, owt *owTest) error {
	_, _, err := walker.PrepareAugmentedTestFilesTree(root, 5, 20, 16, 1024)
	if err != nil {
		return err
	}
	if err := MakeSocket(path.Join(root, "dau/dAddFiles"), "ftGenIrregTiny1.socket"); err != nil {
		return err
	}
	return err
}

var ftGenAugSmall = func(root string, owt *owTest) error {
	_, _, err := walker.PrepareAugmentedTestFilesTree(root, 7, 100, 16, 1024)
	return err
}

var ftUpdAugSmall = func(root string, owt *owTest) error {
	_, _, err := walker.UpdateAugmentedTestFilesTree(root, 5, 10, 3, 1027)
	return err
}

var ftGenSimple = func(root string, owt *owTest) error {
	return common.MakeSimpleTestFilesTree(root)
}

var ftUpdSimple = func(root string, owt *owTest) error {
	return common.UpdateSimpleTestsFilesTree(root)
}

var ftGenSTSimple = func(root string, owt *owTest) error {
	if err := common.MakeSimpleTestFilesTree(root); err != nil {
		return err
	}
	if err := owt.autoSync(); err != nil {
		return err
	}
	if err := common.UpdateSimpleTestsFilesTree(root); err != nil {
		return err
	}
	return nil
}

var ftUpdNoop = func(root string, owt *owTest) error { return nil }

func (owt *owTest) invImport() error {
	if !owt.hasLoadInv {
		return nil
	}
	cPath := path.Join(owt.ltd, "invDump.csv")
	if err := InventoryCsvExport(owt.std, cPath, owt.owo.InvCsAlgos); err != nil {
		return err
	}
	err := owt.oplm.Open(false)
	if err != nil {
		return err
	}
	defer owt.oplm.Close()
	iSs, ok := owt.oplm.GetOlm().Sessions[owt.inventory]
	if !ok {
		return fmt.Errorf("missing %s inventory", owt.inventory)
	}
	ica := owt.owo.InvCsAlgos
	if err := InventoryCsvImport(owt.lgr, owt.oplm, iSs.ReferenceTime, cPath, ica); err != nil {
		return err
	}
	if err := owt.oplm.Close(); err != nil {
		return err
	}
	return nil
}

func (owt *owTest) autoSync() error {
	oplm, err := MakeM2fManager(owt.lgr, "", 0)
	if err != nil {
		return err
	}
	if err = oplm.Create(owt.std, owt.ttd); err != nil {
		return err
	}
	ow := NewOplWalker(
		owt.lgr, 0, nil, oplm,
		&opelog.ToolInformation{CmdLine: "TestAutoSession"},
		&config.OpeLogOptionsType{
			SyncOptionsType: config.SyncOptionsType{
				Check: true,
			},
			Goal:            "update",
			NoInvCheck:      true,
			ResetMilTimeout: 250,
		},
		localfiles.MakeLocalFilesDssa(), localfiles.MakeLocalFilesDssa(),
		owt.std, owt.ttd, "", "",
	)
	if err = ow.Run(); err != nil {
		return err
	}
	return nil
}

func (owt *owTest) makeOplm() (err error) {
	if owt.oplm == nil {
		if owt.hasPbfOplm {
			os.Mkdir(path.Join(owt.ltd, "pbf"), 0750)
			if owt.oplm, err = MakePbfManager(owt.lgr, path.Join(owt.ltd, "pbf", "m2f.pbf"), 0); err != nil {
				return
			}
		} else {
			if owt.oplm, err = MakeM2fManager(owt.lgr, path.Join(owt.ltd, "m2f.pbf"), 0); err != nil {
				return
			}
			oplmi, ok := owt.oplm.(*m2fOplMng)
			if !ok {
				err = errors.New("not an *m2fOplMng")
				return
			}
			oplmi.testMarsh = !owt.noTestMarsh
		}
		if err = owt.oplm.Create(owt.std, owt.ttd); err != nil {
			return
		}
		if err = owt.oplm.Open(false); err != nil {
			return
		}
		if _, err = owt.oplm.AddSession(owt.session1, &opelog.SessionInfo{}); err != nil {
			return
		}
		if _, err = owt.oplm.AddSession(owt.inventory, &opelog.SessionInfo{IsInventory: true}); err != nil {
			return
		}
		if owt.session2 != "" {
			if _, err = owt.oplm.AddSession(owt.session2, &opelog.SessionInfo{}); err != nil {
				return
			}
		}
		if err = owt.oplm.Close(); err != nil {
			return
		}
	}
	return
}

func (owt *owTest) makeOplq() (err error) {
	if owt.hasVlq {
		os.Mkdir(path.Join(owt.ltd, "vlq"), 0750)
		if owt.oplq, err = MakeVeryLongQueue(owt.lgr, path.Join(owt.ltd, "vlq"), 10000); err != nil {
			return
		}
	}
	return
}

func (owt *owTest) setDefLogger() error {
	dbgLgr := common.DbgLogger()
	cliLgr, err := common.CliLogger("TestOplWalker", "DEBUG+2", "stderr")
	infLgr := common.InfoLogger()
	defLgr := common.GetLogger()
	_, _, _, _ = dbgLgr, cliLgr, infLgr, defLgr
	defLgr = infLgr
	if err != nil {
		return err
	}
	if owt.lgr == nil {
		owt.lgr = defLgr
	}
	return nil
}

func (owt *owTest) commonSetup() (err error) {
	if owt.owo == nil {
		owt.owo = &config.OpeLogOptionsType{}
	}
	ctx := "ns"
	defer func() {
		if err == nil {
			return
		}
		err = fmt.Errorf("test \"%s\" - ctx %s - err %s", owt.label, ctx, err)
	}()

	if err = owt.setDefLogger(); err != nil {
		ctx = "setDefLogger"
		return
	}

	if owt.ctd == "" {
		owt.ctd = path.Join(os.TempDir(), "oplCsv")
		os.Mkdir(owt.ctd, 0700)
	}
	owt.std = owt.t.TempDir()
	owt.ltd = owt.t.TempDir()
	owt.ttd = owt.t.TempDir()
	owt.deferred = func() {
		defer walker.SetTestDirRW(owt.std, "source")
		defer walker.SetTestDirRW(owt.ttd, "target")
	}
	if owt.ftgen == nil {
		owt.ftgen = ftGenSmall
	}
	if owt.session1 == "" {
		owt.session1 = "ses1"
	}
	if owt.inventory == "" {
		owt.inventory = "inv"
	}
	if err = owt.makeOplm(); err != nil {
		ctx = "makeOplm"
		return
	}
	if err = owt.ftgen(owt.std, owt); err != nil {
		ctx = "ftgen"
		return
	}
	if err = owt.invImport(); err != nil {
		ctx = "invImport"
		return
	}
	if owt.owo.Goal == "" {
		owt.owo.Goal = "update"
	}
	if len(owt.exclRegs) > 0 {
		owt.owo.SyncOptionsType.ExclListPath = path.Join(owt.ltd, "excl.txt")
		if err := common.Lines2file(owt.exclRegs, owt.owo.SyncOptionsType.ExclListPath); err != nil {
			return err
		}
	}

	// WARN: not fully reliable, could become flaky on low resource dev env
	owt.owo.ResetMilTimeout = 250
	owt.owo.SpecialInterest = owt.specialInterest
	owt.owo.SpeIntPhase = owt.speIntPhase
	owt.owo.Check = !owt.hasNoCheck
	if !owt.hasNoCheck && !owt.hasLoadInv {
		owt.owo.NoInvCheck = true
	}

	if owt.ctDict == nil {
		owt.ctDict = map[string]string{}
	}
	return
}

func (owt *owTest) exportCsv(baseCtx string, session, inventory string) error {
	if owt.hasNoExpCsv {
		return nil
	}
	if (baseCtx == "phase2" && owt.hasNoExpCsv2) || (baseCtx == "phase4" && owt.hasNoExpCsv4) {
		return nil
	}
	csvName := strings.Join(strings.Split(owt.label, " "), "-")
	if baseCtx != "" {
		csvName += "-" + baseCtx
	}
	cPath := fmt.Sprintf("%s.csv", path.Join(owt.ctd, csvName))
	if err := owt.oplm.Open(true); err != nil {
		return err
	}
	defer owt.oplm.Close()
	rpt := RPT_SYNTHETIC
	if owt.owo.ExpRpt == "full" {
		rpt = RPT_FULL
	}
	if err := OplCsvExport(owt.lgr, owt.oplm, cPath, rpt, inventory, session, &RptConfig{ToolInfo: owt.oplTi, IsSorted: true}); err != nil {
		return err
	}
	owt.lgr.Info("exportCsv", "cPath", cPath)
	return nil
}

func (owt *owTest) newOplWalker(session, inventory string) OplWalker {
	if owt.sDss == nil || !owt.noGenSDs {
		owt.sDss = localfiles.MakeLocalFilesDssa()
		if owt.sIoeOpts != nil {
			owt.sDss = proxy.MakeIoErrDss(owt.lgr, owt.sDss, owt.sIoeOpts)
		}
	}
	if owt.tDss == nil || !owt.noGenTDs {
		owt.tDss = localfiles.MakeLocalFilesDssa()
		if owt.tIoeOpts != nil {
			owt.tDss = proxy.MakeIoErrDss(owt.lgr, owt.tDss, owt.tIoeOpts)
		}
	}
	cl := fmt.Sprintf("%s-%s", owt.t.Name(), owt.label)
	if owt.oplTi == nil {
		owt.oplTi = &opelog.ToolInformation{CmdLine: cl}
	}
	return NewOplWalker(
		owt.lgr.With("test", owt.label).With("ctx", owt.ctx), owt.conc,
		owt.oplq, owt.oplm,
		owt.oplTi, owt.owo,
		owt.sDss, owt.tDss, owt.std, owt.ttd,
		session, inventory,
	)
}

func (owt *owTest) checkStats(stats *opelog.ComputedStats, allowRead, allowRemove bool) (res bool) {
	if !stats.IsSet(true) {
		return true
	}
	if !allowRead {
		return
	}
	if !allowRemove {
		res = stats.Create.Number+stats.Update.Number+stats.Remove.Number+stats.MetaChange.Number+stats.Error.Number == 0
	} else {
		res = stats.Create.Number+stats.Update.Number+stats.MetaChange.Number+stats.Error.Number == 0
	}
	return
}

func (owt *owTest) tarTestDirs(baseCtx string) {
	cmd := exec.Command("tar", "cf", path.Join(os.TempDir(), fmt.Sprintf("%s-%s.tar", owt.t.Name(), baseCtx)), path.Dir(owt.std))
	owt.lgr.Info("tarTestDirs", "cmd", cmd)
	if err := cmd.Run(); err != nil {
		owt.lgr.Error("tarTestDirs", "cmd", cmd)
		return
	}
}

func (owt *owTest) expTestDirsCsv(baseCtx string) {
	owt.lgr.Info("expTestDirsCsv", "export", fmt.Sprintf("%s-%s-si.csv", owt.t.Name(), baseCtx))
	if err := InventoryCsvExport(owt.std, path.Join(os.TempDir(), fmt.Sprintf("%s-%s-si.csv", owt.t.Name(), baseCtx)), "md5"); err != nil {
		owt.lgr.Error("expTestDirsCsv", "err", err)
		return
	}
	owt.lgr.Info("expTestDirsCsv", "export", fmt.Sprintf("%s-%s-ti.csv", owt.t.Name(), baseCtx))
	if err := InventoryCsvExport(owt.ttd, path.Join(os.TempDir(), fmt.Sprintf("%s-%s-ti.csv", owt.t.Name(), baseCtx)), "md5"); err != nil {
		owt.lgr.Error("expTestDirsCsv", "err", err)
		return
	}
}

func (owt *owTest) verifWithRsync(baseCtx string) error {
	var (
		out  strings.Builder
		serr strings.Builder
	)
	cmd := exec.Command("rsync", "-i", "--partial", "-rlptD", "--delete", "-c", "--dry-run", owt.std+"/", owt.ttd)
	cmd.Stdout = &out
	cmd.Stderr = &serr
	owt.lgr.Info("verifWithRsync", "cmd", cmd.String())
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("cmd %s err %s", cmd, serr.String())
	}
	sOut := out.String()
	sPossible := ".d..t...... ./\n.d..t...... ./\n"
	lines := strings.Split(sOut, "\n")
	if sOut != sPossible && (len(lines) > 1 || (len(lines) == 1 && lines[0] != "")) {
		fmt.Printf("verifWithRsync:\n%s", sOut)
		owt.tarTestDirs(baseCtx)
		owt.expTestDirsCsv(baseCtx)
		return fmt.Errorf("rsync output %d", len(sOut))
	}
	return nil
}

func (owt *owTest) walkStatsCsv(baseCtx string, session, inventory string) (ctx string, stats *opelog.ComputedStats, err error) {
	defer func() {
		if ctx != "" {
			ctx = fmt.Sprintf("%s: %s", baseCtx, ctx)
		}
	}()
	owt.ctx = baseCtx
	if err = owt.makeOplq(); err != nil {
		ctx = "makeOplq"
		return
	}
	ow := owt.newOplWalker(session, inventory)
	if err = owt.sDss.NewSession(); err != nil {
		ctx = "sDssNewSession"
		return
	}
	if err = owt.tDss.NewSession(); err != nil {
		ctx = "tDssNewSession"
		return
	}
	owi := ow.(*oplWalkerImpl)
	owi.testCtx = baseCtx
	owi.restartCb = owt.restartCb
	if err = ow.Run(); err != nil {
		ctx = "owRun"
		return
	}
	if err = owt.oplm.Open(true); err != nil {
		ctx = "oplmOpen"
		return
	}
	sTs := owt.oplm.GetOlm().Sessions[session].ReferenceTime
	rLe, err := owt.oplm.GetLogicalEntry("")
	if err != nil || rLe == nil || rLe.GetStats(sTs) == nil {
		err = errors.New("no stats on root")
		ctx = "GetStats"
		return
	}
	stats = rLe.GetStats(sTs)
	if err = owt.oplm.Close(); err != nil {
		ctx = "oplmClose"
		return
	}
	if err = owt.exportCsv(baseCtx, session, inventory); err != nil {
		ctx = "exportCsv"
		return
	}
	if nbe := stats.Error.Number; nbe != 0 {
		ctx = "errors"
		err = fmt.Errorf("got %d errors", nbe)
		return
	}
	return
}

func (owt *owTest) runOwTest() (err error) {
	if owt.custoTest != nil {
		return owt.custoTest(owt)
	}
	var stats *opelog.ComputedStats
	if err = owt.commonSetup(); err != nil {
		return
	}
	ctx := "ns"
	defer func() {
		if owt.deferred != nil {
			owt.deferred()
		}
		if err == nil {
			return
		}
		err = fmt.Errorf("test \"%s\" - ctx %s - err %s", owt.label, ctx, err)
	}()

	// phase1dr: possible druryrun
	if owt.hasPreDryrun {
		owt.owo.Dryrun = true
		if ctx, _, err = owt.walkStatsCsv("phase1dr", owt.session1, owt.inventory); err != nil {
			return
		}
		time.Sleep(time.Millisecond)
		owt.owo.Dryrun = false
	}

	// phase1: initial sync request
	if ctx, _, err = owt.walkStatsCsv("phase1", owt.session1, owt.inventory); err != nil {
		return
	}

	// phase2: dryrun
	if !owt.hasNoPhase2 {
		if owt.rsyncVerif {
			time.Sleep(time.Second)
			if err = owt.verifWithRsync("phase2"); err != nil {
				ctx = "phase2"
				err = fmt.Errorf("verifWithRsync: %s", err)
				return
			}
		}
		time.Sleep(time.Millisecond)
		owt.owo.Dryrun = true
		owt.owo.KeepCached = true // to compare w/o resetting state
		if ctx, stats, err = owt.walkStatsCsv("phase2", owt.session1, owt.inventory); err != nil {
			return
		}
		if !owt.checkStats(stats, owt.allowReadPhase2, owt.allowRemovePhase2) {
			ctx = "phase2"
			err = errors.New("stats is set")
			return
		}
	}

	// phase3: update
	owt.owo.Check = !owt.hasNoCheck
	if !owt.hasNoCheck && !owt.hasLoadInv {
		owt.owo.NoInvCheck = true
	}
	if owt.ftupd != nil {
		time.Sleep(time.Millisecond)
		owt.owo.Dryrun = false
		owt.owo.KeepCached = false
		owt.owo.Rm = !owt.hasNoRm
		if err = owt.ftupd(owt.std, nil); err != nil {
			ctx = "ftupd"
			return
		}

		// phase3dr: possible druryrun
		if owt.hasPreDryrun {
			owt.owo.Dryrun = true
			if ctx, _, err = owt.walkStatsCsv("phase3dr", owt.session1, owt.inventory); err != nil {
				return
			}
			time.Sleep(time.Millisecond)
			owt.owo.Dryrun = false
		}
		if ctx, stats, err = owt.walkStatsCsv("phase3", owt.session1, owt.inventory); err != nil {
			return
		}
	}

	// phase4: dryrun for phase3 if applicable
	if owt.ftupd != nil && !owt.hasNoPhase4 {
		if owt.rsyncVerif {
			time.Sleep(time.Second)
			if err = owt.verifWithRsync("phase4"); err != nil {
				ctx = "phase4"
				err = fmt.Errorf("verifWithRsync: %s", err)
				return
			}
		}
		time.Sleep(time.Millisecond)
		owt.owo.Dryrun = true
		owt.owo.KeepCached = true
		if ctx, stats, err = owt.walkStatsCsv("phase4", owt.session1, owt.inventory); err != nil {
			return
		}
		if !owt.checkStats(stats, owt.allowReadPhase4, owt.allowRemovePhase4) {
			ctx = "phase4"
			err = errors.New("stats is set")
		}
	}

	return

}

func custTestNoKeepCached(owt *owTest) (err error) {
	var stats *opelog.ComputedStats
	if err = owt.commonSetup(); err != nil {
		return
	}
	ctx := "ns"
	defer func() {
		if owt.deferred != nil {
			owt.deferred()
		}
		if err == nil {
			return
		}
		err = fmt.Errorf("test \"%s\" - ctx %s - err %s", owt.label, ctx, err)
	}()

	// phase1: initial sync request
	if ctx, _, err = owt.walkStatsCsv("phase1", owt.session1, owt.inventory); err != nil {
		return
	}

	// phase2: dryrun
	time.Sleep(time.Millisecond)
	owt.owo.Dryrun = true
	owt.owo.KeepCached = true
	if ctx, stats, err = owt.walkStatsCsv("phase2", owt.session1, owt.inventory); err != nil {
		return
	}

	// phase1bis: again
	time.Sleep(time.Millisecond)
	owt.owo.KeepCached = false
	owt.owo.Dryrun = false
	if ctx, stats, err = owt.walkStatsCsv("phase1bis", owt.session1, owt.inventory); err != nil {
		return
	}

	// phase2bis: dryrun again
	time.Sleep(time.Millisecond)
	owt.owo.Dryrun = true
	owt.owo.KeepCached = true
	if ctx, stats, err = owt.walkStatsCsv("phase2bis", owt.session1, owt.inventory); err != nil {
		return
	}
	if !owt.checkStats(stats, owt.allowReadPhase2, owt.allowRemovePhase2) {
		ctx = "phase2bis"
		err = errors.New("stats is set")
	}

	return
}

func custTestNewSession(owt *owTest) (err error) {
	var stats *opelog.ComputedStats
	if err = owt.commonSetup(); err != nil {
		return
	}
	ctx := "ns"
	defer func() {
		if owt.deferred != nil {
			owt.deferred()
		}
		if err == nil {
			return
		}
		err = fmt.Errorf("test \"%s\" - ctx %s - err %s", owt.label, ctx, err)
	}()

	// phase1: initial sync request
	if ctx, _, err = owt.walkStatsCsv("phase1", owt.session1, owt.inventory); err != nil {
		return
	}

	// phase2: dryrun
	if !owt.hasNoPhase2 {
		time.Sleep(time.Millisecond)
		owt.owo.Dryrun = true
		owt.owo.KeepCached = true // to compare w/o resetting state
		if ctx, stats, err = owt.walkStatsCsv("phase2", owt.session1, owt.inventory); err != nil {
			return
		}
		if !owt.checkStats(stats, owt.allowReadPhase2, owt.allowRemovePhase2) {
			ctx = "phase2"
			err = errors.New("stats is set")
			return
		}
	}

	// phase3: update
	goal, _ := owt.ctDict["ns-goal"]
	if goal != "" {
		owt.owo.Goal = goal
	}
	owt.owo.Dryrun = false
	if ctx, _, err = owt.walkStatsCsv("phase3", owt.session2, owt.inventory); err != nil {
		return
	}

	// phase4: dryrun for phase3 if applicable
	time.Sleep(time.Millisecond)
	owt.owo.Dryrun = true
	owt.owo.KeepCached = true
	if ctx, stats, err = owt.walkStatsCsv("phase4", owt.session1, owt.inventory); err != nil {
		return
	}
	if !owt.checkStats(stats, owt.allowReadPhase4, owt.allowRemovePhase4) {
		ctx = "phase4"
		err = errors.New("stats is set")
	}

	return
}

func TestManyOplWalkers(t *testing.T) {

	owts := []owTest{
		{
			label:     "update - c0 small simple",
			unSkipped: false,
			lgr:       nil,
			ftgen:     ftGenSmall,
			conc:      0,
			owo:       &config.OpeLogOptionsType{
				// Goals: "update",
			},
			oplm:            nil,
			oplq:            nil,
			hasLoadInv:      false,
			noTestMarsh:     false,
			allowReadPhase2: true,
		},
		{
			label: "load c4 - medium with sync",
			conc:  4,
			ftgen: ftGenMedium,
			owo: &config.OpeLogOptionsType{
				Goal:       "load",
				SyncPeriod: 5,
			},
		},
		{
			label: "load and inv check - c4 small simple",
			ftgen: ftGenSmall,
			conc:  4,
			owo: &config.OpeLogOptionsType{
				Goal:       "load",
				InvCsAlgos: "md5",
			},
			hasLoadInv: true,
		},
		{
			label: "create - c4 tiny",
			ftgen: ftGenTiny,
			conc:  4,
			owo: &config.OpeLogOptionsType{
				Goal: "create",
			},
		},
		{
			label:           "update - c4 tiny",
			ftgen:           ftGenTiny,
			conc:            4,
			allowReadPhase2: true,
		},
		{
			label:           "update - c4 aug small",
			ftgen:           ftGenAugSmall,
			conc:            4,
			allowReadPhase2: true,
		},
		{
			label:             "update - increment - c4 aug small",
			ftgen:             ftGenAugSmall,
			ftupd:             ftUpdAugSmall,
			conc:              4,
			allowReadPhase2:   true,
			allowRemovePhase2: true,
			allowReadPhase4:   true,
			allowRemovePhase4: true,
		},
		{
			label:           "update - nocheck noop-increment",
			ftgen:           ftGenTiny,
			ftupd:           ftUpdNoop,
			conc:            4,
			hasNoCheck:      true,
			allowReadPhase2: true,
			allowReadPhase4: false,
		},
		{
			label:        "update - dryrun",
			ftgen:        ftGenTiny,
			hasPreDryrun: true,
			hasNoPhase2:  true,
		},
		{
			label: "update - read io errors",
			conc:  1,
			ftgen: ftGenTiny,
			owo: &config.OpeLogOptionsType{
				ErrorRate:     "200",
				ExpRpt:        "full",
				EnableRestart: true,
				ClearErrors:   true,
				KeepCached:    true,
			},
			allowReadPhase2: true,
			sIoeOpts: &proxy.IoErrOpts{
				ResetOnNew: true,
				ListRate:   13, StatRate: 13, GetReadCloserRate: 4, ReadRate: 4, RCloseRate: 4,
			},
			restartCb: func(phase string, count int) bool {
				if (phase != "phase1" && phase != "phase2") || count >= 2 {
					return false
				}
				return true
			},
		},
		{
			label: "update - read write io errors",
			conc:  1,
			ftgen: ftGenAugSmall,
			owo: &config.OpeLogOptionsType{
				ErrorRate:     "200",
				ExpRpt:        "full",
				EnableRestart: true,
				ClearErrors:   true,
				KeepCached:    true,
			},
			allowReadPhase2: true,
			sIoeOpts: &proxy.IoErrOpts{
				ResetOnNew: true,
				ListRate:   7, StatRate: 7, GetReadCloserRate: 7, ReadRate: 7, RCloseRate: 7,
			},
			tIoeOpts: &proxy.IoErrOpts{
				ResetOnNew: true,
				ListRate:   7, StatRate: 7, GetReadCloserRate: 7, ReadRate: 7, RCloseRate: 7,
				MkdirRate: 7, SetStatRate: 7, GetWriteCloserRate: 7, WriteRate: 7, WCloseRate: 7, RmRate: 7, SymlinkRate: 7,
			},
			restartCb: func(phase string, count int) bool {
				if (phase != "phase1" && phase != "phase2") || count >= 2 {
					return false
				}
				return true
			},
		},
		{
			label: "update once - inventory - no keep cache then again",
			ftgen: ftGenTiny,
			owo: &config.OpeLogOptionsType{
				SyncOptionsType: config.SyncOptionsType{Check: true},
				InvCsAlgos:      "md5",
			},
			hasLoadInv:      true,
			allowReadPhase2: true,
			custoTest:       custTestNoKeepCached,
		},
		{
			label: "update once - new session",
			ftgen: ftGenAugSmall,
			conc:  4,
			owo: &config.OpeLogOptionsType{
				SyncOptionsType: config.SyncOptionsType{Check: true},
			},
			allowReadPhase2: true,
			allowReadPhase4: true,
			session2:        "ses2",
			custoTest:       custTestNewSession,
		},
		{
			label: "update - irreg and ingnore tiny",
			ftgen: ftGenIrregTiny,
			owo: &config.OpeLogOptionsType{
				SyncOptionsType: config.SyncOptionsType{IgnoreIrreg: true},
			},
			exclRegs:        []string{"^dau/dAddFiles/dStay/dAddFiles/fRemoved.dat$", "^dau/dAddFiles/dStay/dLinks/"},
			allowReadPhase2: true,
		},
		{
			label:             "update - tiny - rsync verified",
			ftgen:             ftGenAugTiny,
			ftupd:             ftUpdAugTinyAfterSec,
			rsyncVerif:        true,
			allowReadPhase2:   true,
			allowRemovePhase2: true,
			allowReadPhase4:   true,
			allowRemovePhase4: true,
		},
		{
			label:             "update - simple - rsync verified",
			ftgen:             ftGenSimple,
			ftupd:             ftUpdSimple,
			rsyncVerif:        true,
			allowReadPhase2:   true,
			allowRemovePhase2: true,
			allowReadPhase4:   true,
			allowRemovePhase4: true,
		},
		{
			label:             "update - simple - presync - rsyncVerif",
			ftgen:             ftGenSTSimple,
			allowReadPhase2:   true,
			allowRemovePhase2: true,
			allowReadPhase4:   true,
			rsyncVerif:        true,
			owo: &config.OpeLogOptionsType{
				SyncOptionsType: config.SyncOptionsType{Rm: true},
			},
		},
		{
			label:             "update - increment - c4 aug small - pbf",
			ftgen:             ftGenAugSmall,
			ftupd:             ftUpdAugSmall,
			conc:              4,
			hasPbfOplm:        true,
			allowReadPhase2:   true,
			allowRemovePhase2: true,
			allowReadPhase4:   true,
			allowRemovePhase4: true,
		},
		{
			label:             "update - increment - c4 aug small - pbf - vlq",
			ftgen:             ftGenAugSmall,
			ftupd:             ftUpdAugSmall,
			conc:              4,
			hasPbfOplm:        true,
			hasVlq:            true,
			allowReadPhase2:   true,
			allowRemovePhase2: true,
			allowReadPhase4:   true,
			allowRemovePhase4: true,
		},
	}

	skipDefault := false
	for it, owt := range owts {
		if skipDefault {
			if !owt.unSkipped {
				owt.lgr.Info("skipped", "test", owt.label)
				continue
			}
		}
		owt.label = fmt.Sprintf("%d - %s", it+1, owt.label)
		owt.t = t
		err := owt.runOwTest()
		require.NoError(t, err, err)
	}
}
