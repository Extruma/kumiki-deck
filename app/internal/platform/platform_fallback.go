// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build !windows && (!darwin || !cgo)

package platform

func newPlatform() Platform { return newOtherPlatform() }
