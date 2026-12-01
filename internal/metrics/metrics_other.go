//go:build !linux

package metrics

import "errors"

func readSystem() (uptime float64, load [3]float64, err error) {
	return 0, load, errors.New("system information is only available on Linux")
}

func readStats() (serverStats, error) {
	return serverStats{}, errors.New("server metrics are only available on Linux")
}
