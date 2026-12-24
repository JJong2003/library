package main

import (
	"context"

	libraryv1 "github.com/JJong2003/library/library-proto/gen/library/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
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
	p, ok := s.publishers[req.GetPublisherId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "출판사 %d번이 없습니다", req.GetPublisherId())
	}
	return p, nil
}

// Delete
func (s *bookServer) DeletePublisher(ctx context.Context, req *libraryv1.DeletePublisherRequest) (*emptypb.Empty, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	publisher, ok := s.publishers[req.GetPublisherId()]

	// 지우려는 id를 불러서 있는 녀석인지 검증한다.
	if !ok {
		return nil, status.Errorf(codes.NotFound, "출판사 %d번이 없습니다.", req.GetPublisherId())
	}

	// 이 출판사를 가리키는 책이 있는지 검사한다. -> 있으면 fail
	for _, book := range s.books {
		if book.GetPublisherId() == publisher.Id {
			return nil, status.Errorf(codes.FailedPrecondition, "출판사 %d번을 사용하는 책(%d)이 있어서 출판사 삭제가 불가능합니다.", publisher.Id, book.Id)
		}
	}
	// 삭제
	delete(s.publishers, req.GetPublisherId())
	return &emptypb.Empty{}, nil
}

// Update
