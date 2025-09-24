package main

import (
	"log"
	"net"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
	gopsnet "github.com/shirou/gopsutil/v3/net"

	pb "performance-testing/proto"

	"google.golang.org/grpc"
)

type metricsServer struct {
	pb.UnimplementedMetricsServiceServer
}

// StreamMetrics continuously streams server metrics
func (s *metricsServer) StreamMetrics(req *pb.MetricsRequest, stream pb.MetricsService_StreamMetricsServer) error {
	for {
		// CPU usage
		cpuPercent, _ := cpu.Percent(time.Second, false)

		// Memory usage
		vm, _ := mem.VirtualMemory()

		// Disk usage (C: drive for Windows)
		diskStat, _ := disk.Usage("C:")

		// Network usage
		netStat, _ :=gopsnet.IOCounters(false)

		// Send metrics
		metrics := &pb.ServerMetrics{
			Timestamp:    time.Now().Format(time.RFC3339),
			CpuUsage:     float32(cpuPercent[0]),
			MemoryUsage:  float32(vm.UsedPercent),
			DiskUsage:    float32(diskStat.UsedPercent),
			NetworkUsage: float32(netStat[0].BytesSent + netStat[0].BytesRecv),
		}

		if err := stream.Send(metrics); err != nil {
			return err
		}
	}
}

func main() {
	listener, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	grpcServer := grpc.NewServer()
	pb.RegisterMetricsServiceServer(grpcServer, &metricsServer{})

	log.Println("Server started on :50051")
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}
