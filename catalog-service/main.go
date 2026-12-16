// Package main is the entrypoint for catalog-service.
//
// @title Catalog Service API
// @version 1.0
// @description Сервис каталога товаров и корзины покупок.
// @BasePath /
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/ForRogue/microservices/eventing/ops"
	httpSwagger "github.com/swaggo/http-swagger"

	_ "github.com/ForRogue/microservices/catalog-service/docs"
	"github.com/ForRogue/microservices/catalog-service/internal"
	"github.com/ForRogue/microservices/eventing"
)

func main() {
	ops.ConfigureLogs("catalog-service")
	if len(os.Args) > 1 && (len(os.Args) != 2 || os.Args[1] != "migrate") {
		log.Fatal("usage: catalog-service [migrate]")
	}
	cfg := internal.LoadConfig()

	db, err := internal.OpenDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer db.Close()

	if err := internal.Migrate(db); err != nil {
		log.Fatalf("failed to apply migrations: %v", err)
	}
	if len(os.Args) == 2 {
		return
	}

	repo := internal.NewRepository(db)
	handler := internal.NewHandler(repo)

	mux := http.NewServeMux()
	ops.Register(mux, db, eventing.CatalogReady, "processed_events", "SELECT count(*) FROM processed_events")
	mux.Handle("/", handler.Routes())
	mux.Handle("/swagger/", httpSwagger.WrapHandler)

	log.Printf("catalog-service listening on :%s", cfg.Port)
	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if err := eventing.Serve(server,
		func(ctx context.Context) {
			eventing.Consume(ctx, "catalog-stock", eventing.OrdersCreated, repo.ApplyCreated)
		},
		func(ctx context.Context) {
			eventing.Consume(ctx, "catalog-notifications", eventing.ApplicationsCreated, repo.ApplyCreated)
		},
	); err != nil {
		log.Fatal(err)
	}
}
