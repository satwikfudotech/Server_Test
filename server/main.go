package main

import (
	"log"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"time"

	pb "performance-testing/proto"

	"google.golang.org/grpc"
)

type metricsServer struct {
	pb.UnimplementedMetricsServiceServer
}

// getCPUUsage — simple system CPU usage (platform dependent)
func getCPUUsage() float32 {
	if runtime.GOOS == "windows" {
		out, err := exec.Command("wmic", "cpu", "get", "loadpercentage").Output()
		if err != nil {
			return 0
		}
		re := regexp.MustCompile(`\d+`)
		matches := re.FindAllString(string(out), -1)
		if len(matches) > 0 {
			val, _ := strconv.Atoi(matches[0])
			return float32(val)
		}
	} else {
		out, err := exec.Command("sh", "-c", "top -bn1 | grep 'Cpu(s)'").Output()
		if err != nil {
			return 0
		}
		re := regexp.MustCompile(`([0-9]+\.[0-9]+) id`)
		match := re.FindStringSubmatch(string(out))
		if len(match) > 1 {
			idle, _ := strconv.ParseFloat(match[1], 32)
			return 100 - float32(idle)
		}
	}
	return 0
}

// getMemoryUsage — returns percentage memory usage
func getMemoryUsage() float32 {
	if runtime.GOOS == "windows" {
		out, err := exec.Command("wmic", "OS", "get", "FreePhysicalMemory,TotalVisibleMemorySize", "/Value").Output()
		if err != nil {
			return 0
		}
		data := string(out)
		freeStr := regexp.MustCompile(`FreePhysicalMemory=(\d+)`).FindStringSubmatch(data)
		totalStr := regexp.MustCompile(`TotalVisibleMemorySize=(\d+)`).FindStringSubmatch(data)

		if len(freeStr) > 1 && len(totalStr) > 1 {
			free, _ := strconv.ParseFloat(freeStr[1], 64)
			total, _ := strconv.ParseFloat(totalStr[1], 64)
			used := (1 - free/total) * 100
			return float32(used)
		}
	}
	return 0
}

// getDiskUsage — percentage of used disk
func getDiskUsage() float32 {
	if runtime.GOOS == "windows" {
		out, err := exec.Command("wmic", "logicaldisk", "where", "DeviceID='C:'", "get", "FreeSpace,Size", "/Value").Output()
		if err != nil {
			return 0
		}
		data := string(out)
		freeStr := regexp.MustCompile(`FreeSpace=(\d+)`).FindStringSubmatch(data)
		sizeStr := regexp.MustCompile(`Size=(\d+)`).FindStringSubmatch(data)

		if len(freeStr) > 1 && len(sizeStr) > 1 {
			free, _ := strconv.ParseFloat(freeStr[1], 64)
			size, _ := strconv.ParseFloat(sizeStr[1], 64)
			used := (1 - free/size) * 100
			return float32(used)
		}
	}
	return 0
}

// getNetworkUsage — simple fake count increment (you can later use counters)
var bytesCount float32

func getNetworkUsage() float32 {
	// In real systems you’d read /proc/net/dev or netstat -e
	bytesCount += 100000 // simulate
	return bytesCount
}

// StreamMetrics continuously streams server vitals
func (s *metricsServer) StreamMetrics(req *pb.MetricsRequest, stream pb.MetricsService_StreamMetricsServer) error {
	for {
		cpuUsage := getCPUUsage()
		memUsage := getMemoryUsage()
		diskUsage := getDiskUsage()
		netUsage := getNetworkUsage()

		metrics := &pb.ServerMetrics{
			Timestamp:    time.Now().Format(time.RFC3339),
			CpuUsage:     cpuUsage,
			MemoryUsage:  memUsage,
			DiskUsage:    diskUsage,
			NetworkUsage: netUsage,
		}

		if err := stream.Send(metrics); err != nil {
			return err
		}

		time.Sleep(2 * time.Second) // slight delay between updates
	}
}

func main() {
	listener, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("❌ Failed to listen: %v", err)
	}

	grpcServer := grpc.NewServer()
	pb.RegisterMetricsServiceServer(grpcServer, &metricsServer{})

	log.Println("✅ Server started on :50051")
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("❌ Failed to serve: %v", err)
	}
}
