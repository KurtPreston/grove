package config

// PruneScope returns the configured scope, defaulting to all branches. The
// command validates it after applying the CLI override.
func (c Config) PruneScope() string {
	if c.Prune == nil || c.Prune.Scope == nil {
		return "all"
	}
	return *c.Prune.Scope
}

// PruneMinAge returns the configured minimum worktree age (e.g. "12h", "1d"),
// or "" when unset. The command validates it after applying --min-age.
func (c Config) PruneMinAge() string {
	if c.Prune == nil || c.Prune.MinAge == nil {
		return ""
	}
	return *c.Prune.MinAge
}
