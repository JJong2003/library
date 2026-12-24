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

func (s *bookServer) CreateAuthor(ctx context.Context, req *libraryv1.CreateAuthorRequest) (*libraryv1.Author, error) {
	a := req.GetAuthor()
	if a.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "author.name이 필요합니다")
	}
	if err := validateYear("birth_year", a.BirthYear); err != nil {
		return nil, err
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
func (s *bookServer) UpdateAuthor(ctx context.Context, req *libraryv1.UpdateAuthorRequest) (*libraryv1.Author, error) {
	// 수정 가능한 필드: 이름, 생년월일

	s.mu.Lock()
	defer s.mu.Unlock()

	// 작가 id를 보고 존재하는지 먼저 확인하고
	originalAuthor, ok := s.authors[req.GetAuthor().GetId()]
	if !ok {
		return nil, status.Error(codes.NotFound, "그런 작가 여기 없습니다")
	}

	cloneOriginalAuthor := proto.Clone(originalAuthor).(*libraryv1.Author)

	// 수정하려는 내용이 수정할 수 있는 내용인지 검사
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) <= 0 {
		return nil, status.Error(codes.InvalidArgument, "수정할 내용이 없습니다.")
	}

	for _, path := range paths {
		switch path {
		case "name":
			if req.GetAuthor().GetName() == "" {
				return nil, status.Error(codes.InvalidArgument, "이름 넣어주세요")
			}
			cloneOriginalAuthor.Name = req.GetAuthor().GetName()
		case "birth_year":
			// 값이 없으면(nil) "모름"으로 비운다.
			if err := validateYear("birth_year", req.GetAuthor().BirthYear); err != nil {
				return nil, err
			}
			cloneOriginalAuthor.BirthYear = req.GetAuthor().BirthYear
		default:
			return nil, status.Errorf(codes.InvalidArgument, "수정할 수 없는 필드입니다.: %s", path)
		}
	}
	// 업데이트 한 작가 돌려줌
	s.authors[cloneOriginalAuthor.GetId()] = cloneOriginalAuthor
	return cloneOriginalAuthor, nil
}

// List
func (s *bookServer) ListAuthors(ctx context.Context, req *libraryv1.ListAuthorsRequest) (*libraryv1.ListAuthorsResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	pageSize := req.GetPageSize()
	if pageSize > 1000 {
		return nil, status.Error(codes.InvalidArgument, "1000 이하의 정수로 입력")
	}
	if pageSize == 0 {
		pageSize = 50
	}

	// 모든 저자를 슬라이스에 담기
	authors := make([]*libraryv1.Author, 0, len(s.authors))
	for _, author := range s.authors {
		authors = append(authors, author)
	}

	// 정렬 조건 살피기
	// 값이 같으면 다음 기준으로 비교하고, 마지막은 항상 id로 끝내 순서를 고정한다.
	switch req.GetSortOption() {
	case libraryv1.ListAuthorsRequest_SORT_OPTION_UNSPECIFIED:
		// 기본: id 내림차순(최신순)
		slices.SortFunc(authors, func(a, b *libraryv1.Author) int {
			return cmp.Compare(b.GetId(), a.GetId())
		})
	case libraryv1.ListAuthorsRequest_SORT_OPTION_NAME_ASC:
		// 이름 오름차순
		slices.SortFunc(authors, func(a, b *libraryv1.Author) int {
			return cmp.Or(
				cmp.Compare(a.GetName(), b.GetName()),
				compareBirthYear(a, b, false),
				cmp.Compare(b.GetId(), a.GetId()),
			)
		})
	case libraryv1.ListAuthorsRequest_SORT_OPTION_NAME_DESC:
		// 이름 내림차순
		slices.SortFunc(authors, func(a, b *libraryv1.Author) int {
			return cmp.Or(
				cmp.Compare(b.GetName(), a.GetName()),
				compareBirthYear(a, b, false),
				cmp.Compare(b.GetId(), a.GetId()),
			)
		})
	case libraryv1.ListAuthorsRequest_SORT_OPTION_BIRTH_YEAR_ASC:
		// 출생연도 오름차순
		slices.SortFunc(authors, func(a, b *libraryv1.Author) int {
			return cmp.Or(
				compareBirthYear(a, b, false),
				cmp.Compare(a.GetName(), b.GetName()),
				cmp.Compare(b.GetId(), a.GetId()),
			)
		})
	case libraryv1.ListAuthorsRequest_SORT_OPTION_BIRTH_YEAR_DESC:
		// 출생연도 내림차순
		slices.SortFunc(authors, func(a, b *libraryv1.Author) int {
			return cmp.Or(
				compareBirthYear(a, b, true),
				cmp.Compare(a.GetName(), b.GetName()),
				cmp.Compare(b.GetId(), a.GetId()),
			)
		})
	default:
		return nil, status.Error(codes.InvalidArgument, "그런 옵션은 없습니다.")
	}

	// 토큰은 이전 페이지에서 마지막으로 보낸 저자의 id이다. 그다음 저자부터 보낸다.
	if token := req.GetPageToken(); token != "" {
		lastID, err := strconv.ParseUint(token, 10, 64)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "잘못된 토큰입니다.")
		}

		idx := slices.IndexFunc(authors, func(a *libraryv1.Author) bool { return a.GetId() == lastID })
		// 저자가 그 사이 삭제됐거나 잘못된 토큰인 경우
		if idx == -1 {
			return nil, status.Error(codes.InvalidArgument, "페이지 토큰이 올바르지 않습니다.")
		}
		authors = authors[idx+1:]
	}

	// 남은 저자가 pageSize보다 많을 때만 자르고 다음 토큰을 만든다.
	var nextPageToken string
	if len(authors) > int(pageSize) {
		authors = authors[:pageSize]
		nextPageToken = strconv.FormatUint(authors[len(authors)-1].GetId(), 10)
	}

	return &libraryv1.ListAuthorsResponse{Authors: authors, NextPageToken: nextPageToken}, nil
}

// compareBirthYear는 출생연도를 비교한다.
// 출생연도를 모르는 저자는 정렬 방향과 상관없이 뒤로 보낸다.
func compareBirthYear(a, b *libraryv1.Author, desc bool) int {
	switch {
	case a.BirthYear == nil && b.BirthYear == nil:
		return 0
	case a.BirthYear == nil:
		return 1
	case b.BirthYear == nil:
		return -1
	}
	if desc {
		return cmp.Compare(b.GetBirthYear(), a.GetBirthYear())
	}
	return cmp.Compare(a.GetBirthYear(), b.GetBirthYear())
}
