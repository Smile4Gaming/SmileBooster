//go:build !windows

package booster

// FindInstalledGames finds nothing outside Windows.
func FindInstalledGames() []FoundGame { return nil }
