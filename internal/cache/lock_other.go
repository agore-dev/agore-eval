//go:build !unix

package cache

import "sync"

var pruneMu sync.Mutex

func lockPrune(path string) (func(), error) {
	pruneMu.Lock()
	return pruneMu.Unlock, nil
}
