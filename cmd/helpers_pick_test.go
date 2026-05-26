package cmd

import (
	"strings"
	"testing"
)

func TestPickSessionArg(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		positional []string
		last       bool
		current    bool
		want       string
		wantErr    string
	}{
		{name: "positional only", positional: []string{"abc123"}, want: "abc123"},
		{name: "last only", last: true, want: "last"},
		{name: "current only", current: true, want: "current"},
		{name: "last and current both set", last: true, current: true, wantErr: "mutually exclusive"},
		{name: "last with positional", positional: []string{"abc"}, last: true, wantErr: "--last"},
		{name: "current with positional", positional: []string{"abc"}, current: true, wantErr: "--current"},
		{name: "none specified", wantErr: "specify a session id"},
		{name: "too many positional", positional: []string{"a", "b"}, wantErr: "expected one session id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := pickSessionArg(tc.positional, tc.last, tc.current)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("pickSessionArg() expected error containing %q, got nil (returned %q)", tc.wantErr, got)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("pickSessionArg() error = %q, want substring %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("pickSessionArg() unexpected error = %v", err)
			}
			if got != tc.want {
				t.Fatalf("pickSessionArg() = %q, want %q", got, tc.want)
			}
		})
	}
}
