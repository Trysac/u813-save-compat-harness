// Package savecompatharness is a small, dependency-free Go library: Engine-neutral harness that keeps saved games from every shipped version, opens them with the new build and checks progress fields against per-field rules
//
// The public API is every exported identifier of this root package. Functions are pure: they do
// no I/O, keep no global mutable state and report invalid input through returned errors.
package savecompatharness
