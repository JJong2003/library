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
func (s *bookServer) UpdatePublisher(ctx context.Context, req *libraryv1.UpdatePublisherRequest) (*libraryv1.Publisher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 수정 가능한 필드: 이름 뿐
	// 파라미터의 id가 존재하는지 검사
	newPublisher := req.GetPublisher()
	originalPublisher, ok := s.publishers[newPublisher.GetId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "출판사 %d번이 없습니다.", newPublisher.GetId())
	}
	// 복사본
	cloneOriginalPublisher := proto.Clone(originalPublisher).(*libraryv1.Publisher)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) <= 0 {
		return nil, status.Error(codes.InvalidArgument, "수정할 내용이 없습니다.")
	}

	for _, path := range paths {
		switch path {
		case "name":
			// 수정하려는 이름이 빈 값("")인지 검사
			if newPublisher.GetName() == "" {
				return nil, status.Error(codes.InvalidArgument, "빈 이름으로 변경 불가")
			}
			cloneOriginalPublisher.Name = newPublisher.GetName()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "수정할 수 없는 필드입니다.: %s", path)
		}
	}

	// 수정하고서는 수정된 퍼블리셔를 반환
	s.publishers[cloneOriginalPublisher.GetId()] = cloneOriginalPublisher
	return cloneOriginalPublisher, nil

}

// List
func (s *bookServer) ListPublishers(ctx context.Context, req *libraryv1.ListPublishersRequest) (*libraryv1.ListPublishersResponse, error) {
	// 1. 읽기만 하니까 RLock
	s.mu.RLock()
	defer s.mu.RUnlock()

	pageSize := req.GetPageSize() //uint32
	if pageSize > 1000 {
		return nil, status.Error(codes.InvalidArgument, "1000 이하의 정수로 입력")
	}
	if pageSize == 0 {
		pageSize = 50
	}

	// 모든 정보를 슬라이스에 담기
	var pbshrs = make([]*libraryv1.Publisher, 0, len(s.publishers))

	for _, publisher := range s.publishers {
		pbshrs = append(pbshrs, publisher)
	}

	// 정렬 조건 살피기
	switch req.GetSortOption() {
	case libraryv1.ListPublishersRequest_SORT_OPTION_UNSPECIFIED:
		// 기본: id 기준 내림차순 정렬하기(최신순)
		slices.SortFunc(pbshrs, func(a, b *libraryv1.Publisher) int {
			return cmp.Compare(b.GetId(), a.GetId())
		})

	case libraryv1.ListPublishersRequest_SORT_OPTION_NAME_ASC:
		// 이름 오름차순
		slices.SortFunc(pbshrs, func(a, b *libraryv1.Publisher) int {
			return cmp.Or(
				cmp.Compare(a.GetName(), b.GetName()),
				cmp.Compare(b.GetId(), a.GetId()),
			)
		})
	case libraryv1.ListPublishersRequest_SORT_OPTION_NAME_DESC:
		// 이름 내림차순
		slices.SortFunc(pbshrs, func(a, b *libraryv1.Publisher) int {
			return cmp.Or(
				cmp.Compare(b.GetName(), a.GetName()),
				cmp.Compare(b.GetId(), a.GetId()),
			)
		})
	default:
		// 모르는 옵션 → InvalidArgument
		return nil, status.Error(codes.InvalidArgument, "그런 옵션은 없습니다.")
	}

	// 토큰이 있는지 검사한다.
	// 토큰이 있으면 거기서부터 페이징을 한다.
	if token := req.GetPageToken(); token != "" {
		lastID, err := strconv.ParseUint(token, 10, 64)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "잘못된 토큰입니다.")
		}

		// lastID를 pbshrs에서 찾는다.
		idx := slices.IndexFunc(pbshrs, func(p *libraryv1.Publisher) bool { return p.GetId() == lastID })

		// 없으면 문제 있음 -> 삭제나 잘못된 토큰 입력
		if idx == -1 {
			return nil, status.Error(codes.InvalidArgument, "페이지 토큰이 올바르지 않습니다.")
		}

		// 문제 없으므로 인덱스 슬라이싱
		pbshrs = pbshrs[idx+1:]
	}

	var nxtPageToken string
	// 자르려는 크기보다, 남은 크기가 더 적은지 검사해봐야 함
	if len(pbshrs) > int(pageSize) {
		pbshrs = pbshrs[:pageSize]
		nxtPageToken = strconv.FormatUint(pbshrs[len(pbshrs)-1].GetId(), 10) //토큰 생성
	}

	// 응답에 넣기
	return &libraryv1.ListPublishersResponse{Publishers: pbshrs, NextPageToken: nxtPageToken}, nil
}
