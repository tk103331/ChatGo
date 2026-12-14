package models

import "strings"

// ExternalAgent owns its model and tools. ACP exposes separate session options.
func ExternalAgent(ref string) bool {
	return strings.HasPrefix(ref, "a2a:") || strings.HasPrefix(ref, "agui:")
}
func OwnRuntime(ref string) bool { return ExternalAgent(ref) || strings.HasPrefix(ref, "acp:") }
func RoomAgent(ref string) bool {
	return strings.HasPrefix(ref, "agent:") || strings.HasPrefix(ref, "acp:") || strings.HasPrefix(ref, "a2a:")
}
func TaskAgent(ref string) bool {
	return ref == "" || strings.HasPrefix(ref, "agent:") || strings.HasPrefix(ref, "a2a:")
}
