package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"log"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	pb "performance-testing/proto"
	"google.golang.org/grpc"
)

type metricsServer struct {
	pb.UnimplementedMetricsServiceServer
}

// --- Helper functions ---

func GetCPUUsage() float32 {
	out, err := exec.Command("wmic", "cpu", "get", "loadpercentage").Output()
	if err != nil {
		log.Printf("Error getting CPU usage: %v", err)
		return 0
	}
	re := regexp.MustCompile(`\d+`)
	match := re.FindString(string(out))
	val, _ := strconv.ParseFloat(match, 32)
	return float32(val)
}

func GetMemoryUsage() float32 {
	out, err := exec.Command("wmic", "OS", "get", "FreePhysicalMemory,TotalVisibleMemorySize", "/Value").Output()
	if err != nil {
		log.Printf("Error getting memory usage: %v", err)
		return 0
	}
	lines := strings.Split(string(out), "\n")
	var free, total float64
	for _, line := range lines {
		if strings.HasPrefix(line, "FreePhysicalMemory") {
			fmt.Sscanf(line, "FreePhysicalMemory=%f", &free)
		}
		if strings.HasPrefix(line, "TotalVisibleMemorySize") {
			fmt.Sscanf(line, "TotalVisibleMemorySize=%f", &total)
		}
	}
	if total == 0 {
		return 0
	}
	used := (1 - (free / total)) * 100
	return float32(used)
}

func GetDiskUsage() float32 {
	out, err := exec.Command("wmic", "logicaldisk", "where", "DeviceID='C:'", "get", "Size,FreeSpace", "/Value").Output()
	if err != nil {
		log.Printf("Error getting disk usage: %v", err)
		return 0
	}
	lines := strings.Split(string(out), "\n")
	var free, total float64
	for _, line := range lines {
		if strings.HasPrefix(line, "FreeSpace") {
			fmt.Sscanf(line, "FreeSpace=%f", &free)
		}
		if strings.HasPrefix(line, "Size") {
			fmt.Sscanf(line, "Size=%f", &total)
		}
	}
	if total == 0 {
		return 0
	}
	used := (1 - (free / total)) * 100
	return float32(used)
}

func GetNetworkUsage() float32 {
	cmd := exec.Command("netstat", "-e")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Run()
	scanner := bufio.NewScanner(&out)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "Bytes") {
			scanner.Scan()
			data := strings.Fields(scanner.Text())
			if len(data) >= 2 {
				recv, _ := strconv.ParseFloat(data[0], 64)
				sent, _ := strconv.ParseFloat(data[1], 64)
				return float32(recv + sent)
			}
		}
	}
	return 0
}

// --- StreamMetrics with context timeout ---
func (s *metricsServer) StreamMetrics(req *pb.MetricsRequest, stream pb.MetricsService_StreamMetricsServer) error {
	ctx, cancel := context.WithTimeout(stream.Context(), 10*time.Second)
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			log.Println("Stream ended: timeout or client disconnected")
			return ctx.Err()

		default:
			metrics := &pb.ServerMetrics{
				Timestamp:    time.Now().Format(time.RFC3339),
				CpuUsage:     GetCPUUsage(),
				MemoryUsage:  GetMemoryUsage(),
				DiskUsage:    GetDiskUsage(),
				NetworkUsage: GetNetworkUsage(),
			}

			if err := stream.Send(metrics); err != nil {
				log.Printf("Error sending metrics: %v", err)
				return err
			}

			time.Sleep(2 * time.Second)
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
