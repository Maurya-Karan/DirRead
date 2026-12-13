package main

import (
	"log"
	"os"

	"gioui.org/app"

	"dirread/internal/cli"
)

func main() {

	if err := cli.CliComm(); err != nil {
		log.Fatalf("Error: %v", err)
	} else {
		os.Exit(0)
	}

	app.Main()
}
