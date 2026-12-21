package config

import "testing"

func TestLoadValidation(t *testing.T) {
	t.Setenv("BACKEND", "redis")
	t.Setenv("ALGORITHM", "fixed")
	if _, err := Load(); err == nil {
		t.Fatal("expected unsupported distributed algorithm error")
	}
	t.Setenv("BACKEND", "memory")
	t.Setenv("CAPACITY", "0")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid capacity error")
	}
}
