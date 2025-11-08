package p2pengine

import (
	"fmt"

	"github.com/raucheacho/chidrop/core/p2p-engine/session"
)

const (
	// FreePlanMaxFileSize is the maximum file size for free plan (2 GB)
	FreePlanMaxFileSize = 2 * 1024 * 1024 * 1024 // 2 GB in bytes
)

// ValidateFileSizeForPlan validates that the file size is within the limits for the given plan
func ValidateFileSizeForPlan(fileSize int64, plan session.PlanType) error {
	switch plan {
	case session.PlanFree:
		if fileSize > FreePlanMaxFileSize {
			return NewError(
				ErrFileSizeExceeded,
				fmt.Sprintf("file size %d bytes exceeds free plan limit of %d bytes (2 GB)", fileSize, FreePlanMaxFileSize),
				nil,
			)
		}
	case session.PlanPremium, session.PlanPro:
		// Premium and Pro plans have unlimited file size
		return nil
	default:
		return fmt.Errorf("invalid plan type: %s", plan)
	}

	return nil
}
