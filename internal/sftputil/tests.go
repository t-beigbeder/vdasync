package sftputil

import (
	"fmt"

	"github.com/t-beigbeder/vdasync/internal/common"
)

func GetSftpsEnv() (user, address, identity, root string, err error) {
	user = common.GetTestEnv("OTVL_TEST_SF_US")
	if user == "" {
		user = "sftp-user"
	}
	address = common.GetTestEnv("OTVL_TEST_SF_AD")
	if address == "" {
		var port int
		port, err = common.GetFreePort()
		if err != nil {
			return
		}
		address = fmt.Sprintf("localhost:%d", port)
	}
	identity = common.GetTestEnv("OTVL_TEST_SF_ID")
	if identity == "" {
		identity = "/local/tmp/id_ssh_test"
	}
	root = common.GetTestEnv("OTVL_TEST_SF_ROOT")
	if root == "" {
		root = "/local/tmp"
	}
	return
}
