//go:build !windows

package sandbox

import (
	"fmt"
	"os"
)

func currentDockerUser() string {
	return fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
}
