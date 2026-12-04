// Command shell runs the native Cyros terminal workspace.
package main

import (
	"log"

	"cyros.com/shell/internal/workspace"
	"github.com/egoist/mygo"
)

func main() {
	mygo.App.WhenReady(workspace.OpenWindow)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
