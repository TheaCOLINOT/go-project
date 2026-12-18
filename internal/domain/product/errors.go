package product

import "errors"

var (
	// ErrInvalidProduct indicates invalid product values.
	ErrInvalidProduct = errors.New("invalid product")
	// ErrNotFound indicates that the requested product does not exist.
	ErrNotFound = errors.New("product not found")
	// ErrCategoryNotFound indicates that the selected category does not exist.
	ErrCategoryNotFound = errors.New("category not found")
	// ErrPriceOverflow indicates that a monetary result cannot fit in int64 cents.
	ErrPriceOverflow = errors.New("product price exceeds supported amount")
	// ErrDuplicateBusinessID allows creation to retry a random identifier collision.
	ErrDuplicateBusinessID = errors.New("product business ID already exists")
)
