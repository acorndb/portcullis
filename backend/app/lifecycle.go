// lifecycle.go wires the realtime hub into domain recorders and starts background loops.
// These are process-level concerns, kept out of route assembly.
package app

import (
	"context"
)

// attachRealtimeHub wires the shared realtime.Hub onto every domain Recorder instance.
func attachRealtimeHub(deps ServeDeps) {
	if deps.RealtimeHub == nil {
		return
	}
	if deps.Platform != nil {
		if deps.Platform.Recorder != nil {
			deps.Platform.Recorder.SetRealtimeHub(deps.RealtimeHub)
		}
		if deps.Platform.Identity != nil && deps.Platform.Identity.Recorder() != nil {
			deps.Platform.Identity.Recorder().SetRealtimeHub(deps.RealtimeHub)
		}
		if deps.Platform.Databases != nil && deps.Platform.Databases.Recorder() != nil {
			deps.Platform.Databases.Recorder().SetRealtimeHub(deps.RealtimeHub)
		}
	}
	if deps.Query != nil && deps.Query.Recorder != nil {
		deps.Query.Recorder.SetRealtimeHub(deps.RealtimeHub)
	}
	if deps.Diagnostics != nil && deps.Diagnostics.Audit != nil {
		deps.Diagnostics.Audit.SetRealtimeHub(deps.RealtimeHub)
	}
}

// startBackgroundLoops starts the in-process diagnostics collection loop.
// Multi-replica safety is guaranteed by the existing instance leases; errors
// inside the loop back off and retry without exiting the process.
func startBackgroundLoops(deps *ServeDeps) {
	bgCtx := deps.LifecycleCtx
	if bgCtx == nil {
		bgCtx = context.Background()
	}
	if deps.Diagnostics != nil {
		go deps.Diagnostics.RunCollectionLoop(bgCtx)
		if deps.Logger != nil {
			deps.Logger.Info("background diagnostics collector started")
		}
	}
}
