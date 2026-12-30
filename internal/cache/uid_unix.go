//go:build unix

package cache

import "strconv"

func currentUID() string { return strconv.Itoa(currentUIDInt()) }
