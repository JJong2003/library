package main

import (
	"cmp"
	"context"
	"slices"
	"strconv"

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
	if b.GetIsbn() == "" {
		return nil, status.Error(codes.InvalidArgument, "book.isbn이 필요합니다")
	}
	if len(b.GetAuthors()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "저자가 한 명 이상 필요합니다")
	}
	if id, ok := findDuplicateID(b.GetAuthors()); ok {
		return nil, status.Errorf(codes.InvalidArgument, "저자 %d번이 중복됐습니다", id)
	}
	if err := validateYear("published_year", b.PublishedYear); err != nil {
		return nil, err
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
	if s.isbnExists(b.GetIsbn(), 0) { // 새 책이라 제외할 id가 없다.
		return nil, status.Errorf(codes.AlreadyExists, "ISBN %s인 책이 이미 있습니다", b.GetIsbn())
	}
	b.Id = s.nextID()
	s.books[b.Id] = b
	return b, nil
}

// isbnExists는 같은 ISBN을 가진 다른 책이 있는지 찾는다. mu를 잠근 상태에서 호출해야 한다.
// excludeID번 책은 검사에서 뺀다. 뺄 책이 없으면 0을 넘긴다(id는 1부터 시작).
//
// DB로 바꿀 때는 함수 안쪽을 SQL 쿼리로 바꾼다.
func (s *bookServer) isbnExists(isbn string, excludeID uint64) bool {
	for _, book := range s.books {
		if book.GetId() != excludeID && book.GetIsbn() == isbn {
			return true
		}
	}
	return false
}

// findDuplicateID는 ids에서 두 번 이상 나온 첫 번째 id를 찾는다. 없으면 false를 돌려준다.
//
// DB로 바꿀 때: 요청에 담긴 목록만 검사하므로 그대로 쓸 수 있다.
// book_author의 기본 키(book_id, author_id)도 같은 중복을 막아 준다.
func findDuplicateID(ids []uint64) (uint64, bool) {
	seen := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return id, true
		}
		seen[id] = true
	}
	return 0, false
}

// bookDetail은 책에 출판사와 저자 정보를 붙인다. mu를 잠근 상태에서 호출해야 한다.
func (s *bookServer) bookDetail(b *libraryv1.Book) *libraryv1.BookDetail {
	detail := &libraryv1.BookDetail{
		Book:      b,
		Publisher: s.publishers[b.GetPublisherId()],
	}
	for _, id := range b.GetAuthors() {
		detail.Authors = append(detail.Authors, s.authors[id])
	}

	return detail
}

// GetBook은 책과 함께 출판사, 저자 정보도 돌려준다.
func (s *bookServer) GetBook(ctx context.Context, req *libraryv1.GetBookRequest) (*libraryv1.BookDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.books[req.GetBookId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "책 %d번이 없습니다", req.GetBookId())
	}

	return s.bookDetail(b), nil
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
			if id, ok := findDuplicateID(newAuthors); ok {
				return nil, status.Errorf(codes.InvalidArgument, "저자 %d번이 중복됐습니다.", id)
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
			// 자기 자신의 ISBN은 중복으로 보지 않는다.
			if s.isbnExists(newBook.GetIsbn(), newBook.GetId()) {
				return nil, status.Errorf(codes.AlreadyExists, "ISBN %s인 책이 이미 있습니다.", newBook.GetIsbn())
			}
			cloneOriginalBook.Isbn = newBook.GetIsbn()
		case "published_year":
			// 값이 없으면(nil) "모름"으로 비운다.
			if err := validateYear("published_year", newBook.PublishedYear); err != nil {
				return nil, err
			}
			cloneOriginalBook.PublishedYear = newBook.PublishedYear
		default:
			return nil, status.Errorf(codes.InvalidArgument, "수정할 수 없는 필드입니다.: %s", path)
		}
	}
	s.books[cloneOriginalBook.Id] = cloneOriginalBook
	return cloneOriginalBook, nil

}

// List
func (s *bookServer) ListBooks(ctx context.Context, req *libraryv1.ListBooksRequest) (*libraryv1.ListBooksResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	pageSize := req.GetPageSize()
	if pageSize > 1000 {
		return nil, status.Error(codes.InvalidArgument, "1000 이하의 정수로 입력")
	}
	if pageSize == 0 {
		pageSize = 50
	}

	// 모든 책을 슬라이스에 담기
	// 저자와 출판사 이름으로도 정렬하므로 BookDetail로 만들어서 담는다.
	books := make([]*libraryv1.BookDetail, 0, len(s.books))
	for _, book := range s.books {
		books = append(books, s.bookDetail(book))
	}

	// 정렬 조건 살피기
	// 선택한 기준의 값이 같으면 compareBookDefault의 순서로 비교한다.
	var compare func(a, b *libraryv1.BookDetail) int
	switch req.GetSortOption() {
	case libraryv1.ListBooksRequest_SORT_OPTION_UNSPECIFIED:
		// 기본: id 내림차순(최신순)
		compare = func(a, b *libraryv1.BookDetail) int {
			return cmp.Compare(b.GetBook().GetId(), a.GetBook().GetId())
		}
	case libraryv1.ListBooksRequest_SORT_OPTION_TITLE_ASC:
		// 제목 오름차순
		compare = func(a, b *libraryv1.BookDetail) int {
			return cmp.Or(cmp.Compare(a.GetBook().GetTitle(), b.GetBook().GetTitle()), compareBookDefault(a, b))
		}
	case libraryv1.ListBooksRequest_SORT_OPTION_TITLE_DESC:
		// 제목 내림차순
		compare = func(a, b *libraryv1.BookDetail) int {
			return cmp.Or(cmp.Compare(b.GetBook().GetTitle(), a.GetBook().GetTitle()), compareBookDefault(a, b))
		}
	case libraryv1.ListBooksRequest_SORT_OPTION_AUTHOR_ASC:
		// 첫 번째 저자 이름 오름차순
		compare = func(a, b *libraryv1.BookDetail) int {
			return cmp.Or(compareFirstAuthor(a, b), compareBookDefault(a, b))
		}
	case libraryv1.ListBooksRequest_SORT_OPTION_AUTHOR_DESC:
		// 첫 번째 저자 이름 내림차순
		compare = func(a, b *libraryv1.BookDetail) int {
			return cmp.Or(compareFirstAuthor(b, a), compareBookDefault(a, b))
		}
	case libraryv1.ListBooksRequest_SORT_OPTION_PUBLISHER_ASC:
		// 출판사 이름 오름차순
		compare = func(a, b *libraryv1.BookDetail) int {
			return cmp.Or(cmp.Compare(a.GetPublisher().GetName(), b.GetPublisher().GetName()), compareBookDefault(a, b))
		}
	case libraryv1.ListBooksRequest_SORT_OPTION_PUBLISHER_DESC:
		// 출판사 이름 내림차순
		compare = func(a, b *libraryv1.BookDetail) int {
			return cmp.Or(cmp.Compare(b.GetPublisher().GetName(), a.GetPublisher().GetName()), compareBookDefault(a, b))
		}
	case libraryv1.ListBooksRequest_SORT_OPTION_PUBLISHED_YEAR_ASC:
		// 출간 연도 오름차순
		compare = func(a, b *libraryv1.BookDetail) int {
			return cmp.Or(comparePublishedYear(a, b, false), compareBookDefault(a, b))
		}
	case libraryv1.ListBooksRequest_SORT_OPTION_PUBLISHED_YEAR_DESC:
		// 출간 연도 내림차순
		compare = func(a, b *libraryv1.BookDetail) int {
			return cmp.Or(comparePublishedYear(a, b, true), compareBookDefault(a, b))
		}
	default:
		return nil, status.Error(codes.InvalidArgument, "그런 옵션은 없습니다.")
	}
	slices.SortFunc(books, compare)

	// 토큰은 이전 페이지에서 마지막으로 보낸 책의 id이다. 그다음 책부터 보낸다.
	if token := req.GetPageToken(); token != "" {
		lastID, err := strconv.ParseUint(token, 10, 64)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "잘못된 토큰입니다.")
		}

		idx := slices.IndexFunc(books, func(d *libraryv1.BookDetail) bool { return d.GetBook().GetId() == lastID })
		// 책이 그 사이 삭제됐거나 잘못된 토큰인 경우
		if idx == -1 {
			return nil, status.Error(codes.InvalidArgument, "페이지 토큰이 올바르지 않습니다.")
		}
		books = books[idx+1:]
	}

	// 남은 책이 pageSize보다 많을 때만 자르고 다음 토큰을 만든다.
	var nextPageToken string
	if len(books) > int(pageSize) {
		books = books[:pageSize]
		nextPageToken = strconv.FormatUint(books[len(books)-1].GetBook().GetId(), 10)
	}

	return &libraryv1.ListBooksResponse{Books: books, NextPageToken: nextPageToken}, nil
}

// compareBookDefault는 선택한 기준의 값이 같을 때 쓰는 비교 순서이다.
// 제목, 첫 번째 저자 이름, 출판사 이름, id 순으로 비교한다.
func compareBookDefault(a, b *libraryv1.BookDetail) int {
	return cmp.Or(
		cmp.Compare(a.GetBook().GetTitle(), b.GetBook().GetTitle()),
		compareFirstAuthor(a, b),
		cmp.Compare(a.GetPublisher().GetName(), b.GetPublisher().GetName()),
		cmp.Compare(b.GetBook().GetId(), a.GetBook().GetId()),
	)
}

// compareFirstAuthor는 첫 번째 저자의 이름을 비교한다.
// 책에는 저자가 항상 한 명 이상 있다(CreateBook, UpdateBook에서 검사).
func compareFirstAuthor(a, b *libraryv1.BookDetail) int {
	return cmp.Compare(a.GetAuthors()[0].GetName(), b.GetAuthors()[0].GetName())
}

// comparePublishedYear는 출간 연도를 비교한다.
// 출간 연도를 모르는 책은 정렬 방향과 상관없이 뒤로 보낸다.
func comparePublishedYear(a, b *libraryv1.BookDetail, desc bool) int {
	switch {
	case a.GetBook().PublishedYear == nil && b.GetBook().PublishedYear == nil:
		return 0
	case a.GetBook().PublishedYear == nil:
		return 1
	case b.GetBook().PublishedYear == nil:
		return -1
	}
	if desc {
		a, b = b, a
	}
	return cmp.Compare(a.GetBook().GetPublishedYear(), b.GetBook().GetPublishedYear())
}
