package main

import (
	"context"

	libraryv1 "github.com/JJong2003/library/library-proto/gen/library/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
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
func (s *bookServer) DeleteAuthor(ctx context.Context, req *libraryv1.DeleteAuthorRequest) (*emptypb.Empty, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 1. 저자가 있는지 점검하기
	_, ok := s.authors[req.GetAuthorId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "저자 %d번이 없습니다.", req.GetAuthorId())
	}

	// 2. 저자를 참조하고 있는 책을 검사하기
	// a. 모든 책을 훑는다.
	for _, book := range s.books {
		// 책이 저자를 포함하고 있는지 확인한다
		// 슬라이스에 저자 정보가 담겨있다.
		for _, authorID := range book.GetAuthors() {
			if req.GetAuthorId() == authorID {
				return nil, status.Errorf(codes.FailedPrecondition, "저자 %d번을 참조하는 책(%d)이 있어서 저자 삭제가 불가능합니다.", authorID, book.GetId())
			}
		}
	}
	delete(s.authors, req.GetAuthorId())
	return &emptypb.Empty{}, nil
}

// Update
