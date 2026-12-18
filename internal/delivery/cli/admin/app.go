package admin

import (
	"context"

	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/shop"
)

func New(ctx context.Context, c *api.Client) *shop.Model { return shop.New(ctx, c, true) }
