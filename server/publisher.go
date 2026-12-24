package main

import (
	"context"

	libraryv1 "github.com/JJong2003/library/library-proto/gen/library/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *bookServer) CreatePublisher(ctx context.Context, req *libraryv1.CreatePublisherRequest) (*libraryv1.Publisher, error) {
	p := req.GetPublisher()
	if p.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "publisher.name이 필요합니다")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	p.Id = s.nextID() // 요청에 담긴 id는 무시한다.
	s.publishers[p.Id] = p
	return p, nil
}

func (s *bookServer) GetPublisher(ctx context.Context, req *libraryv1.GetPublisherRequest) (*libraryv1.Publisher, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.publishers[req.GetId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "출판사 %d번이 없습니다", req.GetId())
	}
	return p, nil
}

// Delete

// Updata
