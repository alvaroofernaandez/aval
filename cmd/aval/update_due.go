package main

import (
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/update"
	"github.com/alvaroofernaandez/aval/internal/release"
)

// updateDue reports whether an update check runs now: never on a dev build,
// with update_check = off or AVAL_NO_UPDATE_CHECK, and at most daily (it
// stamps the attempt). `aval install` and core share it.
func updateDue(enabled bool, now time.Time) bool {
	return release.Channel(currentBuild().Version) != release.ChannelDev && update.ShouldCheckWith(now, enabled)
}
