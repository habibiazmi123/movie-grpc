package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	pb "github.com/habibiazmi123/movie-grpc-monitoring/proto"
	mencache "github.com/habibiazmi123/movie-grpc-monitoring/redis"
	"github.com/habibiazmi123/movie-grpc-monitoring/repository"
	"github.com/habibiazmi123/movie-grpc-monitoring/service"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"

	"github.com/habibiazmi123/movie-grpc-monitoring/config"
	"github.com/habibiazmi123/movie-grpc-monitoring/logger"
	"github.com/habibiazmi123/movie-grpc-monitoring/models"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func init() {
	viper.SetConfigFile(".env")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		log.Fatalf("error reading env file: %v", err)
	}

	DatabaseConnection()
}

var DB *gorm.DB
var err error

func DatabaseConnection() {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		viper.GetString("DB_HOST"),
		viper.GetString("DB_PORT"),
		viper.GetString("DB_USER"),
		viper.GetString("DB_PASSWORD"),
		viper.GetString("DB_NAME"),
		viper.GetString("DB_SSL_MODE"),
	)
	DB, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("Error connecting to the database...", err)
	}

	if err := DB.AutoMigrate(&models.Movie{}); err != nil {
		log.Fatalf("Error during migration: %v", err)
	}

	fmt.Println("Database connection successful using postgres")
}

func main() {
	fmt.Println("gRPC server running")
	ctx := context.Background()
	flag.Parse()

	grpcLis, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("Failed to listen for gRPC: %v", err)
	}

	metricsLis, err := net.Listen("tcp", ":8080")
	if err != nil {
		log.Fatalf("Failed to listen for metrics: %v", err)
	}

	shutdownTracerProvider, err := config.InitTracerProvider(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := shutdownTracerProvider(ctx); err != nil {
			log.Fatalf("failed to shutdown TracerProvider: %s", err)
		}
	}()

	tracer := otel.Tracer("hello")
	logger, err := logger.NewLogger()

	if err != nil {
		log.Fatal(err)
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		Password: "",
		DB:       0,
	})

	mencache := mencache.NewMovieServiceCache(redisClient, 10*time.Minute)

	movieRepo := repository.NewMovieRepository(DB)
	movieService := service.NewMovieService(movieRepo, tracer, logger, mencache)

	grpcServer := grpc.NewServer(
		grpc.StatsHandler(
			otelgrpc.NewServerHandler(
				otelgrpc.WithTracerProvider(otel.GetTracerProvider()),
				otelgrpc.WithPropagators(otel.GetTextMapPropagator()),
			),
		),
	)

	metricsServer := http.NewServeMux()
	metricsServer.Handle("/metrics", promhttp.Handler())

	pb.RegisterMovieServiceServer(grpcServer, movieService)

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		log.Println("Metrics server listening on :8080")
		if err := http.Serve(metricsLis, metricsServer); err != nil {
			log.Printf("Metrics server error: %v", err)
		}
	}()

	go func() {
		defer wg.Done()
		log.Println("gRPC server listening on :50051")
		if err := grpcServer.Serve(grpcLis); err != nil {
			log.Printf("gRPC server error: %v", err)
		}
	}()

	wg.Wait()
}
