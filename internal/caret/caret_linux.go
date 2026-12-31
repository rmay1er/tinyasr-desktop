// Package caret finds the text cursor in the active app.
package caret

// Rect is in screen coordinates, the origin is at the top left.
type Rect struct{ X, Y, W, H float64 }

// Find: Wayland does not tell apps where other windows and their cursors are.
func Find() (r Rect, ok bool) { return r, false }
