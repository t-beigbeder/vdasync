package sftpc

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"path"
	"testing"

	"github.com/pkg/sftp"
	"github.com/stretchr/testify/require"
	"github.com/t-beigbeder/vdasync/dssa"
	"github.com/t-beigbeder/vdasync/internal/common"
	"golang.org/x/crypto/ssh"
)

func SkipIf(t *testing.T) bool {
	if true { // dev mode
		return false
	}
	if common.GetTestEnv("OTVL_TEST_FULL") == "" {
		return true
	}
	if common.GetTestEnv("OTVL_TEST_SFTP") == "" {
		return true
	}
	return false
}

func GetSftpEnv() (user, address, identity, root string) {
	user = common.GetTestEnv("OTVL_TEST_SF_US")
	if user == "" {
		user = "sftp-test-user"
	}
	address = common.GetTestEnv("OTVL_TEST_SF_AD")
	if address == "" {
		address = "sftp-test-server:22"
	}
	identity = common.GetTestEnv("OTVL_TEST_SF_ID")
	if identity == "" {
		identity = "id_ssh_sftp_test"
	}
	root = common.GetTestEnv("OTVL_TEST_SF_ROOT")
	if root == "" {
		root = "sftp_test_root"
	}
	return
}

func GetTestSftpClient(user, address, identity, _ string) (*sftp.Client, error) {
	key, err := os.ReadFile(identity)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return nil, err
	}
	algorithms := ssh.SupportedAlgorithms()
	knownHostsFile := path.Join(os.Getenv("HOME"), ".ssh", "known_hosts")
	khlns, err := common.FileLines(knownHostsFile)
	if err != nil {
		return nil, err
	}
	config := &ssh.ClientConfig{
		Config: ssh.Config{
			KeyExchanges: algorithms.KeyExchanges,
			Ciphers:      algorithms.Ciphers,
			MACs:         algorithms.MACs,
		},
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(signer),
		},
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			hks := key.Type() + " " + base64.StdEncoding.EncodeToString(key.Marshal())
			for _, khln := range khlns {
				marker, hosts, pubKey, comment, rest, err := ssh.ParseKnownHosts([]byte(khln))
				_, _, _, _, _, _ = marker, hosts, pubKey, comment, rest, err
				khs := pubKey.Type() + " " + base64.StdEncoding.EncodeToString(pubKey.Marshal())
				if hks == khs {
					return nil
				}
			}
			return nil
		},
		HostKeyAlgorithms: algorithms.HostKeys,
	}
	sc, err := ssh.Dial("tcp", address, config)
	if err != nil {
		return nil, err
	}
	sfc, err := sftp.NewClient(sc)
	if err != nil {
		return nil, err
	}
	return sfc, nil
}

func GetSftpDss(t *testing.T) dssa.Dssa {
	user, address, identity, root := GetSftpEnv()
	dss, err := MakeSftpClientDssa(user, address, identity, root, 4, GetTestSftpClient, "")
	require.NoError(t, err)
	return dss
}

func Cleanup(ds dssa.Dssa) error {
	sf, ok := ds.(*sftpClient)
	if !ok {
		return errors.New("Cleanup: not a sfc")
	}
	if sf.root == "" || sf.root == "/" {
		return fmt.Errorf("Cleanup: remove %s is dangerous", sf.root)
	}
	sfc, rcb := sf.allocSfcs(fmt.Sprintf("Cleanup on root %s", sf.root))
	defer rcb()
	if err := sfc.RemoveAll(sf.root); err != nil {
		return fmt.Errorf("Cleanup: %s error %v", sf.root, err)
	}
	return sfc.Mkdir(sf.root)
}
