package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sma/internal/managedupdate"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "init" {
		f := flag.NewFlagSet("init", flag.ExitOnError)
		p := managedupdate.Policy{}
		f.StringVar(&p.CenterURL, "center", "", "Existing center origin")
		f.StringVar(&p.PublicKey, "public-key", "", "Trusted Ed25519 public key")
		f.StringVar(&p.NodeID, "node-id", "", "Accepted resource ID")
		f.StringVar(&p.HealthURL, "health", "http://127.0.0.1:9108", "Local Agent origin")
		f.Parse(os.Args[2:])
		if e := managedupdate.Init(p); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		fmt.Println("Root-owned update policy initialized")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	if e := managedupdate.Run(ctx); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
