package payment

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrCard        = errors.New("numéro, date ou CVC de test invalide")
	ErrCartChanged = errors.New("le panier a changé, vérifiez le nouveau total")
)

type Card struct {
	Number string
	Expiry string
	CVC    string
}

func (c Card) Validate(now time.Time) error {
	number := strings.ReplaceAll(c.Number, " ", "")
	if len(number) < 13 || len(number) > 19 || !digits(number) || !luhn(number) {
		return ErrCard
	}
	if (len(c.CVC) != 3 && len(c.CVC) != 4) || !digits(c.CVC) {
		return ErrCard
	}
	month, err := time.Parse("01/06", c.Expiry)
	if err != nil || !now.Before(month.AddDate(0, 1, 0)) {
		return ErrCard
	}
	return nil
}

func digits(value string) bool {
	for _, c := range value {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func luhn(number string) bool {
	sum := 0
	for i := range number {
		n := int(number[i] - '0')
		if (len(number)-i)%2 == 0 {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		sum += n
	}
	return sum > 0 && sum%10 == 0
}
