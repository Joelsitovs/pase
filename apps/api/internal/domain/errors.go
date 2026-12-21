package domain

import "errors"

var (
	ErrNotFound              = errors.New("not found")
	ErrUnauthorized          = errors.New("unauthorized")
	ErrForbidden             = errors.New("forbidden")
	ErrConflict              = errors.New("conflict")
	ErrInvalidInput          = errors.New("invalid input")
	ErrInvalidCredentials    = errors.New("invalid credentials")
	ErrGatePaused            = errors.New("gate paused")
	ErrInvalidSignature      = errors.New("invalid signature")
	ErrWebhookDisabled       = errors.New("webhook disabled")
	ErrTicketNotTransferable = errors.New("ticket not transferable")
	ErrPendingTransfer       = errors.New("pending transfer exists")
	ErrTransferNotPending    = errors.New("transfer not pending")
	ErrTransferExpired       = errors.New("transfer expired")
	ErrMagicLinkInvalid      = errors.New("magic link invalid")
	ErrMagicLinkExpired      = errors.New("magic link expired")
)
