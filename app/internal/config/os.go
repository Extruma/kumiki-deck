// Copyright 2026 Yannik Blees / Extruma. MIT License.

package config

import "runtime"

func isWindows() bool { return runtime.GOOS == "windows" }
