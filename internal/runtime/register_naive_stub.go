//go:build !with_naive_outbound

package runtime

import "github.com/sagernet/sing-box/adapter/outbound"

func registerNaiveOutbound(*outbound.Registry) {}
