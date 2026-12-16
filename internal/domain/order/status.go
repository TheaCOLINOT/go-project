package order

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrTransition = errors.New("changement de statut impossible")
	ErrReason     = errors.New("indiquez un motif de 1 à 500 caractères uniquement pour une annulation")
)

func Next(status string) []string {
	switch status {
	case Pending:
		return []string{Paid, Cancelled}
	case Paid:
		return []string{Shipping, Cancelled}
	case Shipping:
		return []string{Delivered, Cancelled}
	}
	return nil
}

func CancellationReason(status, reason string) (*string, error) {
	reason = strings.TrimSpace(reason)
	if status == Cancelled {
		if reason == "" || utf8.RuneCountInString(reason) > 500 {
			return nil, ErrReason
		}
		return &reason, nil
	}
	if reason != "" {
		return nil, ErrReason
	}
	return nil, nil
}
