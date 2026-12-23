package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Outlain/orbit/collector/adapters"
	"github.com/Outlain/orbit/shared"
)

func run(ctx context.Context, args []string) error {
	usage := errors.New("usage: orbit-agent configure | check -config FILE | pair -config FILE -state DIR -fingerprint SHA256 | run -config FILE -state DIR")
	if len(args) == 0 {
		return usage
	}
	if args[0] == "configure" && len(args) == 1 {
		return configure(os.Stdin, os.Stdout, os.Stderr, detectedCoin("/proc"))
	}
	flags := flag.NewFlagSet("orbit-agent", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("config", "", "path to local configuration")
	dir := flags.String("state", "", "directory for identity")
	pin := flags.String("fingerprint", "", "collector CA SHA-256 digest")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || *path == "" {
		return usage
	}
	cfg, err := loadConfig(*path)
	if err != nil {
		return err
	}
	adapter, err := adapters.New(cfg.Node)
	if err != nil {
		return errors.New("invalid adapter")
	}
	if args[0] == "check" {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		snapshot, err := adapter.Sample(ctx, sessionID(), sessionID())
		if err != nil {
			return errors.New("local node unavailable. Check the service, RPC endpoint and account permissions")
		}
		raw, err := json.Marshal(snapshot)
		if err != nil || shared.Validate(raw) != nil {
			return errors.New("node response does not match the supported schema")
		}
		fmt.Print("Node reachable. Peer detail ")
		fmt.Println(snapshot["peers"].(object)["detail"])
		if notes, ok := snapshot["issues"].([]string); ok && len(notes) > 0 {
			fmt.Println("Unavailable or partial readings", strings.Join(notes, ", "))
		}
		return nil
	}
	if *dir == "" {
		return usage
	}
	info, err := os.Stat(*dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return errors.New("state must be an existing owner-only directory")
	}
	switch args[0] {
	case "pair":
		if *pin == "" {
			return usage
		}
		fmt.Fprint(os.Stderr, "Single-use invitation (stdin) > ")
		s := bufio.NewScanner(io.LimitReader(os.Stdin, 1024))
		if !s.Scan() {
			return errors.New("missing invitation")
		}
		return pair(ctx, cfg, *dir, *pin, strings.TrimSpace(s.Text()))
	case "run":
		return runAgent(ctx, cfg, *dir, adapter)
	default:
		return usage
	}
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		var fsError *os.PathError
		if errors.As(err, &fsError) {
			err = errors.New("cannot update collector state")
		}
		log.Fatal(err)
	}
}
