// Package debounce coalesces high-frequency triggers.
//
// Debouncer runs a cancellable callback after a quiet period. ChanDebouncer
// filters values into a channel and leaves the work to the receiver.
package debounce
