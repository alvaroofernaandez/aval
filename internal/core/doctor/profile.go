package doctor

import "strings"

// checkHookProfile warns, never fails, when the profile is below strict or the
// variable held an unknown value: degrading is allowed but never silent.
func checkHookProfile(p HookProfile) Result {
	switch {
	case p.Warning != "":
		return result("hook-profile", Warn, false, "%s", p.Warning)
	case len(p.Inactive) > 0:
		return result("hook-profile", Warn, false, "profile %s: inactive hooks: %s", p.Name, strings.Join(p.Inactive, ", "))
	}
	return result("hook-profile", OK, false, "profile %s: every hook active", p.Name)
}

// hookProfileResults is the profile check, or nothing when the caller gave none.
func hookProfileResults(opt Options) []Result {
	if opt.HookProfile == nil {
		return nil
	}
	return []Result{checkHookProfile(*opt.HookProfile)}
}
