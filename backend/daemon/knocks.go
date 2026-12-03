package daemon

import (
	"context"
	"time"

	"github.com/tickcount/luci-app-dawnline/backend/awg"
	"github.com/tickcount/luci-app-dawnline/backend/watch"
)

// knocks keeps the watcher told of devices that try to connect with a key no tunnel holds (awg.Knocks,
// watch/knocks.go) until ctx ends. There may be nothing to listen to: no module is loaded before the first
// tunnel is set up, an update takes it out and puts another in, and an older one does not tell at all. None
// of that is an error to report: it is asked again half a minute later, and nobody is shown as trying
// meanwhile.
func knocks(ctx context.Context, w *watch.Watcher) {
	for ctx.Err() == nil {
		awg.Knocks(ctx, w.Knock)
		select {
		case <-ctx.Done():
		case <-time.After(30 * time.Second):
		}
	}
}
