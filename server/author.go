package main

import (
	"context"

	libraryv1 "github.com/JJong2003/library/library-proto/gen/library/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *bookServer) CreateAuthor(ctx context.Context, req *libraryv1.CreateAuthorRequest) (*libraryv1.Author, error) {
	a := req.GetAuthor()
	if a.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "author.name이 필요합니다")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	a.Id = s.nextID()
	s.authors[a.Id] = a
	return a, nil
}

func (s *bookServer) GetAuthor(ctx context.Context, req *libraryv1.GetAuthorRequest) (*libraryv1.Author, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.authors[req.GetAuthorId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "저자 %d번이 없습니다", req.GetAuthorId())
	}
	return a, nil
}

// Delete

// Updata
