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

// metricsServer implements the gRPC MetricsService
type metricsServer struct {
	pb.UnimplementedMetricsServiceServer
}

// StreamMetrics continuously streams server vitals
func (s *metricsServer) StreamMetrics(req *pb.MetricsRequest, stream pb.MetricsService_StreamMetricsServer) error {
	log.Println("📡 Client connected, starting to stream metrics...")

	for {
		// CPU usage (aggregated across all cores)
		cpuPercent, err := cpu.Percent(time.Second, false)
		if err != nil || len(cpuPercent) == 0 {
			log.Printf("⚠️ Failed to get CPU usage: %v", err)
			continue
		}

		// Memory usage
		vm, err := mem.VirtualMemory()
		if err != nil {
			log.Printf("⚠️ Failed to get memory usage: %v", err)
			continue
		}

		// Disk usage (C: drive for Windows, / for Linux)
		diskStat, err := disk.Usage("/")
		if err != nil {
			log.Printf("⚠️ Failed to get disk usage: %v", err)
			continue
		}

		// Network usage
		netStat, err := gopsnet.IOCounters(false)
		if err != nil || len(netStat) == 0 {
			log.Printf("⚠️ Failed to get network usage: %v", err)
			continue
		}

		// Prepare metrics message
		metrics := &pb.ServerMetrics{
			Timestamp:    time.Now().Format(time.RFC3339),
			CpuUsage:     float32(cpuPercent[0]),
			MemoryUsage:  float32(vm.UsedPercent),
			DiskUsage:    float32(diskStat.UsedPercent),
			NetworkUsage: float32(netStat[0].BytesSent + netStat[0].BytesRecv),
		}

		// Send metrics to the client
		if err := stream.Send(metrics); err != nil {
			log.Printf("❌ Error sending metrics to client: %v", err)
			return err // client disconnected or stream broken
		}

		time.Sleep(2 * time.Second) // stream every 2 seconds
	}
}

func main() {
	listener, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("❌ Failed to listen: %v", err)
	}

	grpcServer := grpc.NewServer()
	pb.RegisterMetricsServiceServer(grpcServer, &metricsServer{})

	log.Println("🚀 Metrics gRPC server started on port :50051")
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("❌ Failed to serve: %v", err)
	}
}
