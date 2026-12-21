package domain

import "errors"

var (
	ErrNotFound           = errors.New("not found")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrForbidden          = errors.New("forbidden")
	ErrConflict           = errors.New("conflict")
	ErrInvalidInput       = errors.New("invalid input")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrGatePaused         = errors.New("gate paused")
	ErrInvalidSignature   = errors.New("invalid signature")
	ErrWebhookDisabled    = errors.New("webhook disabled")
)
