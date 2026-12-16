package admin

import (
	"context"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/shop"
)

// New creates the product administration UI; user/order screens belong to P1/P3.
func New(ctx context.Context, c *api.Client) *shop.Model { return shop.New(ctx, c, true) }
