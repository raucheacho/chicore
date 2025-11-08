package p2pengine

import (
	"testing"

	"github.com/raucheacho/chidrop/core/p2p-engine/session"
)

func TestValidateFileSizeForPlan(t *testing.T) {
	tests := []struct {
		name      string
		fileSize  int64
		plan      session.PlanType
		wantError bool
		errorCode ErrorCode
	}{
		{
			name:      "free plan - file within limit (1 GB)",
			fileSize:  1 * 1024 * 1024 * 1024, // 1 GB
			plan:      session.PlanFree,
			wantError: false,
		},
		{
			name:      "free plan - file at exact limit (2 GB)",
			fileSize:  2 * 1024 * 1024 * 1024, // 2 GB
			plan:      session.PlanFree,
			wantError: false,
		},
		{
			name:      "free plan - file exceeds limit (2.5 GB)",
			fileSize:  2.5 * 1024 * 1024 * 1024, // 2.5 GB
			plan:      session.PlanFree,
			wantError: true,
			errorCode: ErrFileSizeExceeded,
		},
		{
			name:      "free plan - file exceeds limit (3 GB)",
			fileSize:  3 * 1024 * 1024 * 1024, // 3 GB
			plan:      session.PlanFree,
			wantError: true,
			errorCode: ErrFileSizeExceeded,
		},
		{
			name:      "free plan - small file (10 MB)",
			fileSize:  10 * 1024 * 1024, // 10 MB
			plan:      session.PlanFree,
			wantError: false,
		},
		{
			name:      "premium plan - small file (1 GB)",
			fileSize:  1 * 1024 * 1024 * 1024, // 1 GB
			plan:      session.PlanPremium,
			wantError: false,
		},
		{
			name:      "premium plan - large file (10 GB)",
			fileSize:  10 * 1024 * 1024 * 1024, // 10 GB
			plan:      session.PlanPremium,
			wantError: false,
		},
		{
			name:      "premium plan - very large file (100 GB)",
			fileSize:  100 * 1024 * 1024 * 1024, // 100 GB
			plan:      session.PlanPremium,
			wantError: false,
		},
		{
			name:      "pro plan - small file (1 GB)",
			fileSize:  1 * 1024 * 1024 * 1024, // 1 GB
			plan:      session.PlanPro,
			wantError: false,
		},
		{
			name:      "pro plan - large file (10 GB)",
			fileSize:  10 * 1024 * 1024 * 1024, // 10 GB
			plan:      session.PlanPro,
			wantError: false,
		},
		{
			name:      "pro plan - very large file (100 GB)",
			fileSize:  100 * 1024 * 1024 * 1024, // 100 GB
			plan:      session.PlanPro,
			wantError: false,
		},
		{
			name:      "invalid plan type",
			fileSize:  1 * 1024 * 1024 * 1024, // 1 GB
			plan:      "invalid",
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateFileSizeForPlan(tt.fileSize, tt.plan)

			if tt.wantError {
				if err == nil {
					t.Errorf("ValidateFileSizeForPlan() expected error but got nil")
					return
				}

				// Check if it's a P2PError with the correct error code
				if tt.errorCode != 0 {
					p2pErr, ok := err.(*P2PError)
					if !ok {
						t.Errorf("ValidateFileSizeForPlan() expected P2PError but got %T", err)
						return
					}
					if p2pErr.Code != tt.errorCode {
						t.Errorf("ValidateFileSizeForPlan() error code = %v, want %v", p2pErr.Code, tt.errorCode)
					}
				}
			} else {
				if err != nil {
					t.Errorf("ValidateFileSizeForPlan() unexpected error: %v", err)
				}
			}
		})
	}
}

func TestFreePlanMaxFileSize(t *testing.T) {
	// Verify the constant is set correctly
	expected := int64(2 * 1024 * 1024 * 1024) // 2 GB
	if FreePlanMaxFileSize != expected {
		t.Errorf("FreePlanMaxFileSize = %d, want %d", FreePlanMaxFileSize, expected)
	}
}

func TestValidateFileSizeForPlan_BoundaryConditions(t *testing.T) {
	tests := []struct {
		name      string
		fileSize  int64
		plan      session.PlanType
		wantError bool
	}{
		{
			name:      "free plan - one byte under limit",
			fileSize:  FreePlanMaxFileSize - 1,
			plan:      session.PlanFree,
			wantError: false,
		},
		{
			name:      "free plan - one byte over limit",
			fileSize:  FreePlanMaxFileSize + 1,
			plan:      session.PlanFree,
			wantError: true,
		},
		{
			name:      "free plan - zero bytes",
			fileSize:  0,
			plan:      session.PlanFree,
			wantError: false,
		},
		{
			name:      "premium plan - zero bytes",
			fileSize:  0,
			plan:      session.PlanPremium,
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateFileSizeForPlan(tt.fileSize, tt.plan)

			if tt.wantError && err == nil {
				t.Errorf("ValidateFileSizeForPlan() expected error but got nil")
			}
			if !tt.wantError && err != nil {
				t.Errorf("ValidateFileSizeForPlan() unexpected error: %v", err)
			}
		})
	}
}
