package main

import (
	"fmt"
	"log"
	"os"

	"gioui.org/app"

	"dirread/internal/cli"
)

func main() {
	//pf := config.MustLoad()
	// wg := &sync.WaitGroup{}

	// wg.Add(2)

	if err := cli.CliComm(); err != nil {
		log.Fatalf("hotkey listener failed: %v", err)
	} else {
		fmt.Println("Closing application")
		os.Exit(0)
	}

	app.Main()
}
