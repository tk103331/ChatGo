//go:build !darwin

package computeruse

func startNativeTakeoverMonitor(tracker *TakeoverTracker) bool { return false }
func stopNativeTakeoverMonitor()                               {}
