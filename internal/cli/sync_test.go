package cli

import (
	"os"
	"strings"
	"testing"
)

func TestVdaSyncCliInter(t *testing.T) {
	// t.Skip("interactive only")
	args := strings.Split(
		"vdasync-test -oplpath /local/tmp/ft0.aio -oplinv di1 -oplses ds1 -oplcmd update"+
			" -source /local/tmp/ftgen0 -target /local/tmp/ftgen0-copy"+
			" -check -csv /local/tmp/ft0-exp-sync.csv -psort -rpt full -oplnoimd"+
			" -level DEBUG",
		" ")
	os.Args = args
	RunSyncCli(nil)
}
