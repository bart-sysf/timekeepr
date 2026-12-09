// Package billability resolves whether time or mileage is billable, following
// the precedence table in SPEC §3.3.
package billability

// ResolveTime returns whether time is billable. An entry override (including
// false) wins, then the project's work-type override, then the project default.
func ResolveTime(projectTimeDefault bool, workTypeOverride, entryOverride *bool) bool {
	if entryOverride != nil {
		return *entryOverride
	}
	if workTypeOverride != nil {
		return *workTypeOverride
	}
	return projectTimeDefault
}

// ResolveMileage returns whether mileage is billable. An entry override
// (including false) wins over the project default.
func ResolveMileage(projectMileageDefault bool, entryOverride *bool) bool {
	if entryOverride != nil {
		return *entryOverride
	}
	return projectMileageDefault
}
