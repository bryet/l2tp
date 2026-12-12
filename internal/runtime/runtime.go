package runtime

import (
	"context"
	"fmt"
	"sync"

	"github.com/sagernet/sing-box/option"
	_ "github.com/sagernet/sing-box/transport/v2rayquic"
)

// Core owns the running sing-box instance. The caller serializes Start, Stop,
// and policy changes; health reads never observe a partially started box.
type Core struct {
	mu        sync.RWMutex
	isRunning bool
	instance  *Box
	ctx       context.Context
}

func NewCore() *Core {
	ctx := Context(context.Background(), InboundRegistry(), OutboundRegistry(),
		EndpointRegistry(), DNSTransportRegistry(), ServiceRegistry(), CertificateProviderRegistry())
	return &Core{ctx: ctx}
}

func (c *Core) GetInstance() *Box {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.instance
}

func (c *Core) IsRunning() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.isRunning && c.healthErrorLocked() == nil
}

// HealthError includes inbound workers that can stop after a successful start.
func (c *Core) HealthError() error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.healthErrorLocked()
}

func (c *Core) healthErrorLocked() error {
	if c.instance == nil {
		return nil
	}
	for _, inbound := range c.instance.Inbound().Inbounds() {
		if checker, ok := inbound.(interface{ HealthError() error }); ok {
			if err := checker.HealthError(); err != nil {
				return fmt.Errorf("inbound %s: %w", inbound.Tag(), err)
			}
		}
	}
	return nil
}

func (c *Core) running() (*Box, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.isRunning || c.instance == nil {
		return nil, fmt.Errorf("sing-box is not running")
	}
	return c.instance, nil
}

func (c *Core) Start(raw []byte) error { return c.start(raw, false) }

// StartServer requires an explicit L2TP inbound in the standalone config.
func (c *Core) StartServer(raw []byte) error { return c.start(raw, true) }

func (c *Core) start(raw []byte, requireInbound bool) error {
	var opt option.Options
	if err := opt.UnmarshalJSONContext(c.ctx, raw); err != nil {
		return fmt.Errorf("unmarshal config: %w", err)
	}
	if requireInbound && len(opt.Inbounds) == 0 {
		return fmt.Errorf("configuration must contain an L2TP inbound")
	}
	instance, err := NewBox(Options{Context: c.ctx, Options: opt})
	if err != nil {
		return err
	}
	if err := instance.Start(); err != nil {
		return err
	}
	c.mu.Lock()
	c.instance = instance
	c.isRunning = true
	c.mu.Unlock()
	return nil
}

func (c *Core) Stop() error {
	c.mu.Lock()
	instance := c.instance
	c.instance = nil
	c.isRunning = false
	c.mu.Unlock()
	if instance == nil {
		return nil
	}
	return instance.Close()
}

func (c *Core) KickUserSessions(user string) int {
	box, err := c.running()
	if err != nil {
		return 0
	}
	kicked := 0
	for _, inbound := range box.Inbound().Inbounds() {
		if kicker, ok := inbound.(interface{ KickUserSessions(string) int }); ok {
			kicked += kicker.KickUserSessions(user)
		}
	}
	return kicked
}
