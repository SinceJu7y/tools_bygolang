package main

import (
	"log"

	"github.com/SinceJu7y/tools_bygolang/router"
	"github.com/SinceJu7y/tools_bygolang/service"
	"github.com/SinceJu7y/tools_bygolang/store"
)

func main() {
	if err := store.InitMySQL(); err != nil {
		log.Fatalf("mysql init failed: %v", err)
	}

	service.StartStorageCleaner()

	if err := router.SetupRouter().Run(":8080"); err != nil {
		log.Fatalf("server start failed: %v", err)
	}
}
