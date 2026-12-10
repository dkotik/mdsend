package main

import (
	"context"
	"net/mail"
	"testing"
	"time"

	"github.com/urfave/cli/v3"
)

func TestSenderAndFluctuationFlags(t *testing.T) {
	for _, tt := range []struct {
		name string
		from string
	}{
		{name: "short sender flag", from: "-f"},
		{name: "long sender flag", from: "--from"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			from, fluctuate := *flagFrom, *flagFluctuate
			called := false
			command := &cli.Command{
				Name:  "flags-test",
				Flags: []cli.Flag{&from, &fluctuate},
				Action: func(ctx context.Context, command *cli.Command) error {
					called = true
					if got := command.Value("from").(mail.Address).Address; got != "sender@example.test" {
						t.Errorf("sender = %q, want sender@example.test", got)
					}
					if got := command.Value("fluctuate").(time.Duration); got != 2*time.Second {
						t.Errorf("fluctuation = %s, want 2s", got)
					}
					return nil
				},
			}
			if err := command.Run(t.Context(), []string{"flags-test", tt.from, "sender@example.test", "--fluctuate", "2s"}); err != nil {
				t.Fatal(err)
			}
			if !called {
				t.Fatal("command action was not called")
			}
		})
	}
}
