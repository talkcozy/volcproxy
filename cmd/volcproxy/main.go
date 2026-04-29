package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"volcproxy/internal/apikey"
	"volcproxy/internal/config"
	"volcproxy/internal/model"
	"volcproxy/internal/proxy"
	"volcproxy/internal/quota"
	"volcproxy/internal/web"
	"volcproxy/pkg/db"
)

var (
	configPath = "config.yaml"
	pidFile    = "data/volcproxy.pid"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "start":
		daemon := false
		for _, arg := range os.Args[2:] {
			if arg == "--daemon" || arg == "-d" {
				daemon = true
			}
		}
		if daemon {
			startDaemon()
		} else {
			startServer()
		}
	case "stop":
		stopServer()
	case "status":
		showStatus()
	case "stats":
		showStats()
	case "init":
		initConfig()
	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`VolcProxy - 火山引擎模型代理

用法:
  volcproxy start [--daemon]   启动代理服务
  volcproxy stop               停止后台服务
  volcproxy status             查看服务状态
  volcproxy stats              查看使用统计
  volcproxy init               生成默认配置文件`)
}

func startServer() {
	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	if len(cfg.APIKeys) == 0 {
		log.Fatal("未配置 API Key，请在 config.yaml 中添加 api_keys")
	}

	database, err := db.Open(cfg.Database.Path)
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer database.Close()

	quotaMgr, err := quota.NewManager(database, cfg.Models.DailyQuota, cfg.Reset.Timezone)
	if err != nil {
		log.Fatalf("初始化额度管理器失败: %v", err)
	}

	keyPool := apikey.NewPool(cfg.APIKeys)
	client := model.NewClient(cfg.Server.BaseURL)
	selector := model.NewSelector(cfg.Models.Priority, quotaMgr, keyPool)
	handler := proxy.NewHandler(selector, client, quotaMgr)

	proxyMux := proxy.NewProxyMux(handler)
	webServer := web.NewServer(cfg, quotaMgr, keyPool, cfg.Models.Priority)

	proxySrv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.ProxyPort),
		Handler: proxyMux,
	}
	webSrv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.WebPort),
		Handler: webServer.Handler(),
	}

	// write pid
	writePID()

	go func() {
		log.Printf("[proxy] 代理服务启动在 :%d", cfg.Server.ProxyPort)
		if err := proxySrv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("代理服务异常: %v", err)
		}
	}()

	go func() {
		log.Printf("[web] 管理界面启动在 :%d", cfg.Server.WebPort)
		if err := webSrv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("管理界面异常: %v", err)
		}
	}()

	log.Printf("[proxy] 已加载 %d 个模型, %d 个 API Key", len(cfg.Models.Priority), len(cfg.APIKeys))
	log.Printf("[proxy] 使用方式: export OPENAI_BASE_URL=http://localhost:%d/v1", cfg.Server.ProxyPort)

	// graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("[proxy] 正在关闭...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	proxySrv.Shutdown(ctx)
	webSrv.Shutdown(ctx)
	removePID()
	log.Println("[proxy] 已停止")
}

func startDaemon() {
	exe, _ := os.Executable()
	args := []string{"start"}

	attr := &os.ProcAttr{
		Dir:   filepath.Dir(exe),
		Env:   os.Environ(),
		Files: []*os.File{os.Stdin, os.Stdout, os.Stderr},
	}

	// re-run without --daemon
	proc, err := os.StartProcess(exe, append([]string{exe}, args...), attr)
	if err != nil {
		log.Fatalf("启动后台进程失败: %v", err)
	}

	fmt.Printf("VolcProxy 已在后台启动 (PID: %d)\n", proc.Pid)
	proc.Release()
}

func stopServer() {
	pid, err := readPID()
	if err != nil {
		fmt.Println("服务未运行")
		return
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		fmt.Println("找不到进程:", pid)
		removePID()
		return
	}

	if err := proc.Signal(syscall.SIGTERM); err != nil {
		fmt.Printf("停止失败: %v\n", err)
		return
	}

	fmt.Printf("已发送停止信号到 PID %d\n", pid)
}

func showStatus() {
	pid, err := readPID()
	if err != nil {
		fmt.Println("状态: 未运行")
		return
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		fmt.Println("状态: 未运行 (PID 文件残留)")
		removePID()
		return
	}

	// check if process is alive
	if err := proc.Signal(syscall.Signal(0)); err != nil {
		fmt.Println("状态: 未运行 (进程已退出)")
		removePID()
		return
	}

	cfg, _ := config.Load(configPath)
	fmt.Printf("状态: 运行中 (PID: %d)\n", pid)
	if cfg != nil {
		fmt.Printf("代理端口: %d\n", cfg.Server.ProxyPort)
		fmt.Printf("管理端口: %d\n", cfg.Server.WebPort)
		fmt.Printf("模型数量: %d\n", len(cfg.Models.Priority))
	}
}

func showStats() {
	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	database, err := db.Open(cfg.Database.Path)
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer database.Close()

	loc, _ := time.LoadLocation(cfg.Reset.Timezone)
	today := time.Now().In(loc).Format("2006-01-02")

	rows, err := database.Query(
		"SELECT model_id, prompt_tokens, completion_tokens, total_tokens, request_count FROM model_usage WHERE date = ? ORDER BY total_tokens DESC",
		today,
	)
	if err != nil {
		log.Fatalf("查询失败: %v", err)
	}
	defer rows.Close()

	fmt.Printf("=== %s 使用统计 ===\n\n", today)
	fmt.Printf("%-42s %10s %10s %10s %6s\n", "模型", "输入", "输出", "总计", "请求")
	fmt.Println("─────────────────────────────────────────────────────────────────────────────────")

	var grandTotal int64
	for rows.Next() {
		var modelID string
		var prompt, completion, total, count int64
		rows.Scan(&modelID, &prompt, &completion, &total, &count)
		grandTotal += total
		fmt.Printf("%-42s %10s %10s %10s %6d\n", modelID, fmtTokens(prompt), fmtTokens(completion), fmtTokens(total), count)
	}

	totalQuota := int64(len(cfg.Models.Priority)) * int64(cfg.Models.DailyQuota)
	fmt.Println("─────────────────────────────────────────────────────────────────────────────────")
	fmt.Printf("总计: %s / %s tokens\n", fmtTokens(grandTotal), fmtTokens(totalQuota))
}

func initConfig() {
	if _, err := os.Stat(configPath); err == nil {
		fmt.Println("config.yaml 已存在")
		return
	}

	cfg := config.DefaultConfig()
	cfg.APIKeys = []string{"your-api-key-here"}
	if err := cfg.Save(configPath); err != nil {
		log.Fatalf("生成配置失败: %v", err)
	}
	fmt.Println("已生成 config.yaml，请编辑填入 API Key")
}

func writePID() {
	os.MkdirAll(filepath.Dir(pidFile), 0755)
	os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())), 0644)
}

func readPID() (int, error) {
	data, err := os.ReadFile(pidFile)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(string(data))
}

func removePID() {
	os.Remove(pidFile)
}

func fmtTokens(n int64) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f万", float64(n)/10000)
	}
	return fmt.Sprintf("%d", n)
}
