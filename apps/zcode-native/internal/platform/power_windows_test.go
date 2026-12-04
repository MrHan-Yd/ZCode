//go:build windows

package platform

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestWindowsPowerRequestsLifecycleAndErrors(t *testing.T) {
	for _, stage := range []string{"", "create", "set", "clear", "close", "set+close"} {
		t.Run(stage, func(t *testing.T) {
			want := errors.New("native failure")
			var events []string
			api := windowsPowerAPI{
				create: func() (uintptr, error) {
					events = append(events, "create")
					if stage == "create" {
						return 0, want
					}
					return 42, nil
				},
				set: func(h uintptr, kind uint32) error {
					if h != 42 || kind != powerRequestSystemRequired {
						t.Fatalf("unsafe request %d/%d", h, kind)
					}
					events = append(events, "set")
					if stage == "set" || stage == "set+close" {
						return want
					}
					return nil
				},
				clear: func(h uintptr, kind uint32) error {
					if h != 42 || kind != powerRequestSystemRequired {
						t.Fatalf("wrong clear %d/%d", h, kind)
					}
					events = append(events, "clear")
					if stage == "clear" {
						return want
					}
					return nil
				},
				close: func(h uintptr) error {
					if h != 42 {
						t.Fatalf("wrong handle %d", h)
					}
					events = append(events, "close")
					if stage == "close" || stage == "set+close" {
						return want
					}
					return nil
				},
			}
			lease, err := acquireWindowsPower(context.Background(), api)
			if stage == "create" {
				if !errors.Is(err, want) || lease != nil || !reflect.DeepEqual(events, []string{"create"}) {
					t.Fatalf("create cleanup: %v %v", events, err)
				}
				return
			}
			if stage == "set" || stage == "set+close" {
				if !errors.Is(err, want) || lease != nil || !reflect.DeepEqual(events, []string{"create", "set", "close"}) {
					t.Fatalf("set cleanup: %v %v", events, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			err = lease.Close()
			if stage == "" && err != nil || stage != "" && !errors.Is(err, want) {
				t.Fatalf("close error: %v", err)
			}
			if second := lease.Close(); !errors.Is(second, err) {
				t.Fatalf("idempotent error: %v vs %v", second, err)
			}
			if !reflect.DeepEqual(events, []string{"create", "set", "clear", "close"}) {
				t.Fatalf("cleanup sequence: %v", events)
			}
		})
	}
}
