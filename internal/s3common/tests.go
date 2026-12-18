package s3common

import "github.com/t-beigbeder/vdasync/internal/common"

func SkipS3() bool {
	if true { // dev mode
		return false
	}
	if common.GetTestEnv("OTVL_TEST_FULL") == "" {
		return true
	}
	if common.GetTestEnv("OTVL_TEST_S3") == "" {
		return true
	}
	return false
}
