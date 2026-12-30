package cache

import "strings"

// DriverImplVersion returns a driver-specific implementation version included
// in Stage 1 rollout cache keys. Change the corresponding constant whenever a
// driver's observable behavior changes.
func DriverImplVersion(driver string) string {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "builtin":
		return "builtin/v1"
	case "cli":
		return "cli/v1"
	case "model":
		return "model/v1"
	case "":
		return "unknown/v1"
	default:
		return strings.ToLower(strings.TrimSpace(driver)) + "/v1"
	}
}
