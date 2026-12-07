// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package config

import "runtime"

func isWindows() bool { return runtime.GOOS == "windows" }
