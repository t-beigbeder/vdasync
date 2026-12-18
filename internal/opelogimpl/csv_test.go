package opelogimpl

import (
	"log/slog"
	"os"
	"path"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/t-beigbeder/vdasync/config"
	"github.com/t-beigbeder/vdasync/internal/common"
	"github.com/t-beigbeder/vdasync/internal/dssaimpl/localfiles"
	"github.com/t-beigbeder/vdasync/internal/walker"
	"github.com/t-beigbeder/vdasync/opelog"
)

func TestCsvExport(t *testing.T) {
	var (
		lgr *slog.Logger
		err error
	)
	lgr = common.GetLogger()
	// lgr = common.InfoLogger()
	// lgr, err = common.CliLogger("TestOplWalker", "DEBUG+2", "stderr")
	// lgr = common.DbgLogger()
	require.NoError(t, err)

	lgr.Debug("TestCsvExport: started")
	std := t.TempDir()
	defer walker.SetTestDirRW(std, "source")
	ltd := t.TempDir()
	ttd := t.TempDir()
	defer walker.SetTestDirRW(ttd, "target")

	// require.NoError(t, ftGenTiny(std))
	// require.NoError(t, ftGenMedium(std))
	require.NoError(t, ftGenAugSmall(std, nil))
	lgr.Debug("TestCsvExport: FileTreeGenerated")

	cPath := path.Join(ltd, "invDump.csv")
	require.NoError(t, InventoryCsvExport(std, cPath, "md5"))
	testMarsh := true
	oplm, err := makeTestM2fManager(lgr, path.Join(ltd, "m2f.opl"), 5, testMarsh, std, ttd)
	require.NoError(t, err)
	require.Contains(t, oplm.GetOlm().Sessions, "di")
	iTs := oplm.GetOlm().Sessions["di"].ReferenceTime
	require.NoError(t, InventoryCsvImport(lgr, oplm, iTs, cPath, "md5"))
	require.NoError(t, oplm.Close())

	ow := NewOplWalker(
		lgr, 4, nil, oplm,
		&opelog.ToolInformation{CmdLine: "TestCsvExport"},
		&config.OpeLogOptionsType{
			SyncOptionsType: config.SyncOptionsType{
				Check: true,
			},
			Goal:            "update",
			ResetMilTimeout: 250,
			InvCsAlgos:      "md5",
			NoInvCheck:      false,
		},
		localfiles.MakeLocalFilesDssa(), localfiles.MakeLocalFilesDssa(),
		std, ttd,
		"ds", "di")
	err = ow.Run()
	require.NoError(t, err)

	oplmRo, err := openTestM2fManagerRO(lgr, path.Join(ltd, "m2f.opl"), testMarsh)
	require.NoError(t, err)
	require.Contains(t, oplmRo.GetOlm().Sessions, "ds")
	sTs := oplm.GetOlm().Sessions["ds"].ReferenceTime
	rLe, err := oplmRo.GetLogicalEntry("")
	require.NoError(t, err)
	require.Zero(t, rLe.GetStats(sTs).Error.Number)

	ctd := path.Join(os.TempDir(), "oplCsv")
	os.Mkdir(ctd, 0700)
	csvPath := path.Join(ctd, "csv-test-full.csv")
	require.NoError(t, OplCsvExport(lgr, oplmRo, csvPath, RPT_FULL, "di", "ds", &RptConfig{ToolInfo: &opelog.ToolInformation{}, IsSorted: true, PartsSize: 100}))

	csvPath = path.Join(ctd, "csv-test-synth.csv")
	require.NoError(t, OplCsvExport(lgr, oplmRo, csvPath, RPT_SYNTHETIC, "di", "ds", nil))
}

func TestInterCsvExport(t *testing.T) {
	t.Skip("interactive")
	oplPath := "/local/tmp/ft1.aio"
	csvPath := "/local/tmp/ft1-exp-service.csv"
	invName := "di1"
	var (
		lgr *slog.Logger
		err error
	)
	lgr = common.GetLogger()
	// lgr = common.InfoLogger()
	// lgr, err = common.CliLogger("TestOplWalker", "DEBUG+2", "stderr")
	lgr = common.DbgLogger()
	require.NoError(t, err)

	lgr.Debug("TestInterCsvExport: started")
	oplmRo, err := openTestM2fManagerRO(lgr, oplPath, false)
	require.NoError(t, err)
	require.NoError(t, OplCsvExport(lgr, oplmRo, csvPath, RPT_SYNTHETIC, invName, "", &RptConfig{ToolInfo: &opelog.ToolInformation{}}))
}
