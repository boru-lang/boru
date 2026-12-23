// Package core stands in for the kernel (core/go) at its import path: the
// names the purity gate refuses, and near misses beside them.
package core

import "io"

// Registry has the fields the gate refuses, and one it lets a pure word
// read.
type Registry struct {
	Output         io.Writer
	ErrOutput      io.Writer
	Input          io.Reader
	Warn           func(r *Registry, msg string)
	OnRegisterHook func(name string)
	Capabilities   *CapabilityRegistry
	Manager        any
	SDKCache       map[string]any
	BaseDir        string
}

// InheritObserveHooks is refused; MarkReady is not.
func (r *Registry) InheritObserveHooks(parent *Registry) { r.Warn = parent.Warn }
func (r *Registry) MarkReady()                           {}

// CapabilityRegistry is the host's store: every method of it is refused.
type CapabilityRegistry struct{ store map[string]any }

func NewCapabilityRegistry() *CapabilityRegistry {
	return &CapabilityRegistry{store: map[string]any{}}
}

func (c *CapabilityRegistry) Get(name string) (any, bool, error) {
	v, ok := c.store[name]
	return v, ok, nil
}

func Cap[T any](r *Registry, name string) (T, bool, error) {
	var zero T
	return zero, false, nil
}

func CapOrStore[T any](r *Registry, name string, mk func() T) (T, error) {
	return mk(), nil
}

const CapPolicy = "engine.policy"

func PrintHandler(r *Registry) {}

// Other has a field named as a refused one is: a near miss.
type Other struct{ Output io.Writer }

// Value and Canon are a near miss: the kernel's ordinary API.
type Value struct{ n int }

func Canon(v Value) string { return "" }

// Shared is a package-level variable of the kernel's: a pure word writes
// no package-level variable, its own or another package's.
var Shared int
