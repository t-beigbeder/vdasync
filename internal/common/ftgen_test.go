package common

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFileTreeGenerateSmall(t *testing.T) {
	td := t.TempDir()
	require.NoError(t, FileTreeGenerate(td, 100, 30000, 2, 1024, false, 0))
	td2 := t.TempDir()
	SetTestEnv("OTVL_TEST_FT_LNK", "5000")
	require.NoError(t, FileTreeGenerate(td2, 100, 30000, 2, 1024, false, 0))
	td3 := t.TempDir()
	SetTestEnv("OTVL_TEST_FT_LNK", "1000")
	require.NoError(t, FileTreeGenerate(td3, 100, 30000, 2, 1024, false, 0))
	require.True(t, true)
}

func TestFileTreeGenerateLarge(t *testing.T) {
	td := t.TempDir()
	require.NoError(t, FileTreeGenerate(td, 10, 20, 1, 1024, true, 0))
	require.NoError(t, FileTreeGenerate(td, 1000, 100000, 2, 1024, true, 0))
	require.NoError(t, FileTreeGenerate(td, 10, 20, 1, 1024, false, 0))
	td = t.TempDir()
	require.NoError(t, FileTreeGenerate(td, 100, 10000, 2, 1024, false, 0))
	td = t.TempDir()
	require.NoError(t, FileTreeGenerate(td, 250, 25000, 2, 32768, false, 3))
	require.True(t, true)
}

func TestFileTreeGenerateXLarge(t *testing.T) {
	if GetTestEnv("OTVL_TEST_FULL") == "" {
		t.Skip("OTVL_TEST_FULL not set")
	}
	td := t.TempDir()
	require.NoError(t, FileTreeGenerate(td, 10000, 1000000, 3, 16, false, 8))
	require.True(t, true)
}
