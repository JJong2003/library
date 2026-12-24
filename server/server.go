package main

import (
	"sync"

	libraryv1 "github.com/JJong2003/library/library-proto/gen/library/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// bookServer는 데이터를 메모리에만 저장한다. 서버를 끄면 사라진다.
type bookServer struct {
	// 아직 구현하지 않은 RPC는 여기서 Unimplemented 에러를 돌려준다.
	libraryv1.UnimplementedBookServiceServer

	mu         sync.RWMutex // RPC는 여러 고루틴에서 동시에 실행되므로 map을 보호한다.
	lastID     uint64
	books      map[uint64]*libraryv1.Book
	publishers map[uint64]*libraryv1.Publisher
	authors    map[uint64]*libraryv1.Author
}

func newBookServer() *bookServer {
	return &bookServer{
		books:      make(map[uint64]*libraryv1.Book),
		publishers: make(map[uint64]*libraryv1.Publisher),
		authors:    make(map[uint64]*libraryv1.Author),
	}
}

// nextID는 mu를 잠근 상태에서 호출해야 한다.
func (s *bookServer) nextID() uint64 {
	s.lastID++
	return s.lastID
}

// validateYear는 연도가 1~3000 사이인지 검사한다. nil은 "모름"이므로 통과시킨다.
func validateYear(field string, year *int32) error {
	if year != nil && (*year < 1 || *year > 3000) {
		return status.Errorf(codes.InvalidArgument, "%s는 1~3000 사이여야 합니다: %d", field, *year)
	}
	return nil
}
