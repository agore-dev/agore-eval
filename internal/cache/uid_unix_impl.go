//go:build unix

package cache

import "os"

func currentUIDInt() int { return os.Getuid() }
