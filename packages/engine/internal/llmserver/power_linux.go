//go:build linux

package llmserver

// SystemOnACPower reports whether this machine is currently on mains power.
func SystemOnACPower() bool {
	return OnACPower("/sys/class/power_supply")
}

