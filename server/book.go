package main

import (
	"context"

	libraryv1 "github.com/JJong2003/library/library-proto/gen/library/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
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
	b, ok := s.books[req.GetBookId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "책 %d번이 없습니다", req.GetBookId())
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

// Delete
func (s *bookServer) DeleteBook(ctx context.Context, req *libraryv1.DeleteBookRequest) (*emptypb.Empty, error) {
	s.mu.Lock()
	defer s.mu.Unlock() // 어차피 지울건데 이게 필요할까 싶기도...

	_, ok := s.books[req.GetBookId()]
	if ok {
		delete(s.books, req.GetBookId())
		return &emptypb.Empty{}, nil
	}
	return nil, status.Errorf(codes.NotFound, "책 %d번이 없습니다.", req.GetBookId())
}

// Update
func (s *bookServer) UpdateBook(ctx context.Context, req *libraryv1.UpdateBookRequest) (*libraryv1.Book, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 새로 반영하려는 책 정보
	newBook := req.GetBook()

	// 수정하려는 책의 id가 존재하는지 검사한다.
	originalBook, ok := s.books[newBook.GetId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "책 %d번이 없습니다.", req.GetBook().GetId())
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) <= 0 {
		// 어째서인지 수정할 내용이 없는 경우
		// 기존 내용과 같다는 의미이는 아님.
		return nil, status.Error(codes.InvalidArgument, "수정할 내용이 없습니다(기존 내용과 같다는 의미가 아님).")
	}

	cloneOriginalBook := proto.Clone(originalBook).(*libraryv1.Book) // 책을 내용까지 깊은 복사.(타입 단언)

	// 각 마스크 필드에 따라서 책 정보를 수정한다.
	// 매 케이스마다 정말 수정할 내용이 있는지도 검사한다(빈 문자열, nil 등)
	for _, path := range paths {
		// 수정 가능한 필드
		// 제목, 저자, 출판사, isbn, 출간일
		switch path {
		case "title":
			if newBook.GetTitle() == "" {
				return nil, status.Errorf(codes.InvalidArgument, "빈 제목으로 수정하지 못합니다.")
			}
			cloneOriginalBook.Title = newBook.GetTitle()
		case "authors":
			newAuthors := newBook.GetAuthors()
			if len(newAuthors) <= 0 {
				return nil, status.Errorf(codes.InvalidArgument, "저자가 없는 경우에는 '미상'으로 수정하세요.")
			}
			for _, id := range newAuthors {
				// 작가가 존재하는지 확인
				if _, ok := s.authors[id]; !ok {
					return nil, status.Errorf(codes.InvalidArgument, "저자 %d번이 없습니다.", id)
				}
			}
			// 작가가 모두 있으면 수정
			cloneOriginalBook.Authors = newAuthors
		case "publisher_id":
			// 출판사 id 검증
			_, ok := s.publishers[newBook.GetPublisherId()]
			if !ok {
				return nil, status.Errorf(codes.InvalidArgument, "출판사 %d번이 없습니다.", newBook.GetPublisherId())
			}
			// 출판사 존재함
			cloneOriginalBook.PublisherId = newBook.GetPublisherId()
		case "isbn":
			if newBook.GetIsbn() == "" {
				return nil, status.Errorf(codes.InvalidArgument, "빈 isbn으로 수정하지 못합니다.")
			}
			cloneOriginalBook.Isbn = newBook.GetIsbn()
		case "published_year":
			if newBook.GetPublishedYear() == 0 {
				return nil, status.Errorf(codes.InvalidArgument, "출간 연도를 입력해주세요.")
			}
			cloneOriginalBook.PublishedYear = newBook.PublishedYear
		default:
			return nil, status.Errorf(codes.InvalidArgument, "수정할 수 없는 필드입니다.: %s", path)
		}
	}
	s.books[cloneOriginalBook.Id] = cloneOriginalBook
	return cloneOriginalBook, nil

}
