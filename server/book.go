package main

import (
	"context"

	libraryv1 "github.com/JJong2003/library/library-proto/gen/library/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *bookServer) CreateBook(ctx context.Context, req *libraryv1.CreateBookRequest) (*libraryv1.Book, error) {
	b := req.GetBook()
	if b.GetTitle() == "" {
		return nil, status.Error(codes.InvalidArgument, "book.title이 필요합니다")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.publishers[b.GetPublisherId()]; !ok {
		return nil, status.Errorf(codes.InvalidArgument, "출판사 %d번이 없습니다", b.GetPublisherId())
	}
	for _, id := range b.GetAuthors() {
		if _, ok := s.authors[id]; !ok {
			return nil, status.Errorf(codes.InvalidArgument, "저자 %d번이 없습니다", id)
		}
	}
	b.Id = s.nextID()
	s.books[b.Id] = b
	return b, nil
}

// GetBook은 책과 함께 출판사, 저자 정보도 돌려준다.
func (s *bookServer) GetBook(ctx context.Context, req *libraryv1.GetBookRequest) (*libraryv1.BookDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.books[req.GetId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "책 %d번이 없습니다", req.GetId())
	}

	detail := &libraryv1.BookDetail{
		Book:      b,
		Publisher: s.publishers[b.GetPublisherId()],
	}
	for _, id := range b.GetAuthors() {
		detail.Authors = append(detail.Authors, s.authors[id])
	}
	return detail, nil
}
