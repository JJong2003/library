package main

import (
	"log"
	"net"

	libraryv1 "github.com/JJong2003/library/library-proto/gen/library/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const addr = "localhost:50051"

func main() {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("포트 열기 실패: %v", err)
	}

	s := grpc.NewServer()
	libraryv1.RegisterBookServiceServer(s, newBookServer())
	reflection.Register(s) // grpcurl이 .proto 파일 없이 서비스 목록을 조회할 수 있게 한다.

	log.Printf("gRPC 서버 시작: %s", addr)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("서버 종료: %v", err)
	}
}
