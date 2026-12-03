//go:build !unix && !windows

package runtime

import (
	"errors"
	"os"
)

func installedFileID(*os.File) (string, error) {
	return "", errors.New("unavailable Runtime file identity")
}
