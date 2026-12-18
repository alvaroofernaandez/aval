//go:build unix || windows

package main

import (
	"context"
	"runtime"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/config"
	"github.com/alvaroofernaandez/aval/internal/core/update"
)

// updateRefreshEvery is how often core asks whether an update check is due;
// the daily stamp decides, so most ticks cost one stat.
const updateRefreshEvery = 10 * time.Minute

// startUpdateRefresh keeps the cache update.check reads fresh while core
// serves, first right away. The setting is read at each tick, so turning it off needs no
// restart. stop ends it.
func startUpdateRefresh(c cmdIO, home string) (stop func()) {
	t := time.NewTicker(updateRefreshEvery)
	done := make(chan struct{})
	due := func(now time.Time) bool {
		us, _, _ := resolveUI(uiFlags{}, c.env, config.Path(c.env, home, runtime.GOOS))
		return updateDue(us.UpdateCheck, now)
	}
	check := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		update.CheckLatest(ctx, currentBuild().Version)
	}
	go refreshUpdates(time.Now(), t.C, done, due, check)
	return func() { t.Stop(); close(done) }
}

// refreshUpdateGap caps core's checks whatever happens to the daily stamp,
// which a cache dir that cannot be written never records.
const refreshUpdateGap = 24 * time.Hour

// refreshUpdates runs check at start and at each due tick until done closes,
// at most once per refreshUpdateGap.
func refreshUpdates(start time.Time, ticks <-chan time.Time, done <-chan struct{}, due func(time.Time) bool, check func()) {
	var last time.Time
	try := func(now time.Time) {
		if (last.IsZero() || now.Sub(last) >= refreshUpdateGap) && due(now) {
			last = now
			check()
		}
	}
	try(start)
	for {
		select {
		case <-done:
			return
		case now := <-ticks:
			try(now)
		}
	}
}
