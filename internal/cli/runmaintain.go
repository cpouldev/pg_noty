package cli

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/cpouldev/pg_noty/internal/schema"
)

func runMaintenanceLoop(ctx context.Context, deps runDependencies) {
	interval := deps.maintenanceInterval
	if interval <= 0 {
		interval = time.Minute
	}
	timer := time.NewTimer(interval)
	defer timer.Stop()
	var retryCreate, retryDrop bool
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			retryCreate, retryDrop = maintenancePass(ctx, deps, retryCreate, retryDrop)
			delay := interval
			if retryCreate || retryDrop {
				// Spread replicas out after contention. Never repeat DDL inside a pass.
				delay = interval/2 + rand.N(interval/2+1)
			}
			timer.Reset(delay)
		}
	}
}

// Defer only the first lock timeout per operation to the next scheduled pass.
type retryingPartitionDDL struct{}

func maintenancePass(ctx context.Context, deps runDependencies, retryCreate, retryDrop bool) (bool, bool) {
	if deps.dryRun {
		_ = schema.PlanMaintenance(time.Now(), deps.cfg, nil)
		return false, false
	}
	_, createErr := schema.Maintain(context.WithValue(ctx, retryingPartitionDDL{}, retryCreate), deps.pool, deps.cfg, deps.schemaOpts)
	_, dropErr := schema.ApplyRetention(context.WithValue(ctx, retryingPartitionDDL{}, retryDrop), deps.pool, deps.cfg, deps.schemaOpts)
	return errors.Is(createErr, schema.ErrLockTimeout), errors.Is(dropErr, schema.ErrLockTimeout)
}
