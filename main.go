package main

import (
	"context"
	"flag"
	"log"

	"github.com/example/terraform-provider-nucleussec/internal/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
)

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "start provider in debug mode")
	flag.Parse()

	opts := providerserver.ServeOpts{
		Address: "registry.terraform.io/example/nucleussec",
		Debug:   debug,
	}

	if err := providerserver.Serve(context.Background(), provider.New("dev"), opts); err != nil {
		log.Fatal(err)
	}
}
