package main

import (
	"context"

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
				return nil, status.Error(codes.InvalidArgument, "이름 넣어주세용")
			}
			cloneOriginalAuthor.Name = req.GetAuthor().GetName()
		case "birth_year":
			if req.GetAuthor().GetBirthYear() == 0 {
				return nil, status.Error(codes.InvalidArgument, "태어난 해를 적으세용")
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
