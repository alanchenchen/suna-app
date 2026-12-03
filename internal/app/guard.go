package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// SetGuardMode updates only the Runtime's shared Guard setting. The expected
// snapshot prevents acting on a known stale confirmation; the protocol has no CAS.
func (a *App) SetGuardMode(ctx context.Context, hello *protocol.HelloResult, expected, mode string) error {
	switch mode {
	case "readonly", "ask", "smart", "auto":
	default:
		return errors.New("invalid guard mode")
	}
	a.mu.RLock()
	conn, before := a.conn, a.config
	switch {
	case conn == nil || connectionClosed(conn) || a.status != StatusReady:
		a.mu.RUnlock()
		return errNotConnected
	case a.hello == nil || !a.hello.Catalog.HasMethod(protocol.MethodConfigGet) || !a.hello.Catalog.HasMethod(protocol.MethodConfigSet):
		a.mu.RUnlock()
		return errors.New("runtime does not support guard configuration")
	case a.hello != hello || before == nil || before.GuardMode != expected:
		a.mu.RUnlock()
		return errors.New("the runtime or guard mode changed; review the current setting and try again")
	}
	a.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := conn.Call(ctx, protocol.MethodConfigSet, protocol.ConfigSetParams{Action: protocol.ConfigActionUpdateGeneral, GuardMode: mode})
	if err != nil {
		return err
	}
	config, err := decodeConnectionConfig(raw)
	if err != nil {
		return fmt.Errorf("invalid guard configuration response: %w", err)
	}
	if config.GuardMode != mode {
		return errors.New("runtime did not confirm the requested guard mode")
	}
	a.cacheConfig(conn, before, config)
	return nil
}
