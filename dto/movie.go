package dto

import (
	pb "github.com/habibiazmi123/movie-grpc-monitoring/proto"
)

type MovieListResult struct {
	Movies       []*pb.Movie
	TotalRecords int64
}
