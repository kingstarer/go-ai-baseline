package access

// NewSimC supplies the third-protocol exercise. Register it alongside A and B
// for the exercise. It uses one-based output numbers and a 0–1000 brightness
// level named level_permille. C offers observation and brightness control,
// without reboot or writable sampling configuration.
func NewSimC() Adapter {
	return newSimulator(simProtocol{
		info:      Info{Code: "sim-c", Name: "模拟厂家 C"},
		portField: "output", brightnessField: "level_permille", brightnessUnit: "permille", maxBrightness: 1000, portBase: 1,
		intervalField: "sample_seconds", intervalUnit: "s", unitsPerSecond: 1, deferred: true, onlineList: true,
	})
}
