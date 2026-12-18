//go:build unix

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
// serves. The setting is read at each tick, so turning it off needs no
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
	go refreshUpdates(t.C, done, due, check)
	return func() { t.Stop(); close(done) }
}

// refreshUpdates runs check at each due tick until done closes.
func refreshUpdates(ticks <-chan time.Time, done <-chan struct{}, due func(time.Time) bool, check func()) {
	for {
		select {
		case <-done:
			return
		case now := <-ticks:
			if due(now) {
				check()
			}
		}
	}
}
