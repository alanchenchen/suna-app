//go:build !darwin && !windows

package runtime

import "errors"

func observePID(pid int) (func() (bool, error), func() string, func(), error) {
	return nil, nil, nil, errors.New("runtime process observation is unsupported on this platform")
}
