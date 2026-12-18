package cli

import (
	"os"
	"strings"
	"testing"
)

func TestVdaSyncCliInter(t *testing.T) {
	t.Skip("interactive only")
	args := strings.Split(
		"vdasync-test -oplpath /local/tmp/ft1.aio -oplinv di1 -oplses ds1 -oplcmd update"+
			" -source /local/tmp/ftgen1 -target /local/tmp/ftgen1-copy"+
			" -check -oplnoimd -csv /local/tmp/ft1-exp-sync.csv -psort -rpt full"+
			" -level DEBUG+2",
		" ")
	os.Args = args
	RunSyncCli(nil)
}
