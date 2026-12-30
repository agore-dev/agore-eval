//go:build !unix

package cache

func currentUID() string { return "user" }
