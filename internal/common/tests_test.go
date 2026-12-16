package common

import (
	"os"
	"path"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLog(t *testing.T) {
	sll := GetTestEnv("GO_TEST_LOG_LEVEL")
	GetLogger().Error("an error message", "with", "that", "GO_TEST_LOG_LEVEL", sll)
	GetLogger().Info("a message", "with", "that")
	GetLogger().Debug("another message", "that is for", "debug")
	il := doGetLogger("INFO")
	il.Debug("not displayed")
	il.Info("displayed")
}

func TestMakeTestFile(t *testing.T) {
	ft := path.Join(t.TempDir(), "TestFileGetPut.dat")
	for _, size := range []int64{1023, 32*1024 - 1, 32*1024*1024 - 1, 32 * 1024 * 1024} {
		err := MakeTestFile(ft, int(size))
		require.Nil(t, err)
		fi, err := os.Stat(ft)
		require.Nil(t, err)
		require.Equal(t, size, fi.Size())

	}
}

func TestMakeTestFilesTree(t *testing.T) {
	td := t.TempDir()
	sad, saf, err := MakeTestFilesTree(td, 7, 100, 16, 6*1024*1024)
	require.Nil(t, err)
	GetLogger().Debug("TestMakeTestFilesTree", "td", td, "sad", sad, "saf", saf)
}

func TestMakeAugmentedTestFilesTree(t *testing.T) {
	td := t.TempDir()
	sad, saf, err := MakeAugmentedTestFilesTree(td, 7, 100, 16, 6*1024*1024)
	GetLogger().Debug("TestMakeAugmentedTestFilesTree", "td", td, "sad", sad, "saf", saf)
	require.Nil(t, err)
}

func TestMakeSimpleTestFilesTree(t *testing.T) {
	td := t.TempDir()
	require.NoError(t, MakeSimpleTestFilesTree(td))
	require.NoError(t, UpdateSimpleTestsFilesTree(td))
}

func TestGetenv(t *testing.T) {
	t.Skip("interactive")
	require.NotEmpty(t, GetTestEnv("HOME"))
	require.Equal(t, "poc-proxy:22", GetTestEnv("OTVL_TEST_SF_AD"))
	require.Empty(t, GetTestEnv("NONOTestGetenv"))
	SetTestEnv("NONOTestGetenv", "yes")
	require.Equal(t, "yes", GetTestEnv("NONOTestGetenv"))
}
