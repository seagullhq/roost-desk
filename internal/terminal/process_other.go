//go:build !linux

package terminal

import "errors"

func start(string, []string) (process, error) {
	return nil, errors.New("the terminal works only on Linux")
}
