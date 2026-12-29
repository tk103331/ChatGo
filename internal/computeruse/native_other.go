//go:build !darwin

package computeruse

import (
	"context"
	"errors"
)

func nativeInputAvailable() bool                                              { return false }
func nativeDisplays() []Display                                               { return nil }
func nativeCursor() (float64, float64, error)                                 { return 0, 0, errors.ErrUnsupported }
func nativeMouseMove(x, y float64, heldButton string, mods Mod) error         { return errors.ErrUnsupported }
func nativeMouseButton(string, bool, float64, float64, int, Mod) error        { return errors.ErrUnsupported }
func nativeScroll(dx, dy float64, mods Mod) error                             { return errors.ErrUnsupported }
func nativeKey(k KeySpec, down bool, mods Mod) error                          { return errors.ErrUnsupported }
func nativeTypeText(ctx context.Context, text string) error                   { return errors.ErrUnsupported }
func nativeLetGo() error                                                      { return errors.ErrUnsupported }
func nativeCmdQ(code uint16) bool                                             { return false }
