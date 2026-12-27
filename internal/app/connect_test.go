package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/soundadam/nju-connect/internal/backend"
	"github.com/soundadam/nju-connect/internal/config"
)

func TestCredentialRejectedErrorKeepsTheStableToken(t *testing.T) {
	err := error(&CredentialRejectedError{cause: backend.ErrCredentialRejected})
	if !strings.HasPrefix(err.Error(), "credential_rejected: ") || !errors.Is(err, backend.ErrCredentialRejected) {
		t.Fatalf("error = %q", err)
	}
}

func TestSignInWithoutAPersonReportsTheFirstRejection(t *testing.T) {
	attempts := 0
	var configured config.Config
	err := signIn(context.Background(), Deps{}, &configured, func() error {
		attempts++
		return backend.ErrCredentialRejected
	})
	var rejected *CredentialRejectedError
	if attempts != 1 || !errors.As(err, &rejected) {
		t.Fatalf("attempts = %d, err = %v", attempts, err)
	}
}
