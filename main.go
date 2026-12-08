package main

import (
	"context"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/koreaaitel/terraform-provider-koreaaitel/internal/provider"
)

var (
	version    = "dev"
	apiBaseURL = "https://api.koreaaitel.com"
)

func main() {
	err := providerserver.Serve(context.Background(), provider.New(version, apiBaseURL), providerserver.ServeOpts{
		Address: "registry.terraform.io/koreaaitel/koreaaitel",
	})
	if err != nil {
		log.Fatal(err)
	}
}
