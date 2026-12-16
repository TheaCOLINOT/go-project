package cart

import (
	"errors"
	"github.com/TheaCOLINOT/go-project/internal/domain/product"
	"math"
	"time"
)

type Cart struct {
	ID         string
	BusinessID string
	UserID     string
	UpdatedAt  time.Time
}

type CartItem struct {
	ID         string
	BusinessID string
	CartID     string
	ProductID  string
	Quantity   int
}

var (
	ErrInvalid        = errors.New("invalid cart input")
	ErrNotFound       = errors.New("cart item not found")
	ErrUnavailable    = errors.New("product unavailable")
	ErrStock          = errors.New("insufficient stock")
	ErrAmountOverflow = errors.New("cart amount exceeds supported amount")
	ErrEmpty          = errors.New("cart is empty")
)

// Line includes current product data, never a client-supplied price.
type Line struct {
	CartItem
	Product           product.Product
	UnitPriceTTCCents int64
	SubtotalTTCCents  int64
}

// View is a consistent cart snapshot with calculated monetary totals.
type View struct {
	Cart
	Items         []Line
	TotalTTCCents int64
}

// ValidQuantity checks the shared API/SQL quantity bounds.
func ValidQuantity(quantity int) bool { return quantity > 0 && int64(quantity) <= math.MaxInt32 }

// Calculate recomputes all monetary fields with overflow checks.
func (v *View) Calculate() error {
	v.TotalTTCCents = 0
	for i := range v.Items {
		line := &v.Items[i]
		if !ValidQuantity(line.Quantity) {
			return ErrInvalid
		}
		price, err := line.Product.PriceTTC()
		if err != nil {
			return err
		}
		if price > math.MaxInt64/int64(line.Quantity) {
			return ErrAmountOverflow
		}
		line.UnitPriceTTCCents = price
		line.SubtotalTTCCents = price * int64(line.Quantity)
		if line.SubtotalTTCCents > math.MaxInt64-v.TotalTTCCents {
			return ErrAmountOverflow
		}
		v.TotalTTCCents += line.SubtotalTTCCents
	}
	return nil
}
