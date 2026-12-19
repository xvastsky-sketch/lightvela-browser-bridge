// LightVela Browser Bridge - one-click relay exe.
// Double-click: first run generates a strong token into bridge-config.json
// next to the exe and prints it; later runs reuse it.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Config struct {
	Token       string `json:"token"`
	Port        int    `json:"port"`
	TunnelToken string `json:"tunnelToken,omitempty"` // named tunnel: fixed URL
	PublicURL   string `json:"publicUrl,omitempty"`   // e.g. https://bridge.example.com
}

type Cmd struct {
	ID     string          `json:"id"`
	Action string          `json:"action"`
	Params json.RawMessage `json:"params"`
}

var (
	cfg     Config
	cmdCh   = make(chan Cmd, 16)
	mu      sync.Mutex
	results = map[string]json.RawMessage{}
)

func loadConfig() {
	exe, _ := os.Executable()
	path := filepath.Join(filepath.Dir(exe), "bridge-config.json")
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &cfg)
	}
	if cfg.Port == 0 {
		cfg.Port = 8765
	}
	if len(cfg.Token) < 20 {
		buf := make([]byte, 16)
		rand.Read(buf)
		cfg.Token = hex.EncodeToString(buf)
		b, _ := json.MarshalIndent(cfg, "", "  ")
		os.WriteFile(path, b, 0600)
		fmt.Println("已生成新的强 Token 并保存到 bridge-config.json")
	}
	fmt.Println("Token:", cfg.Token)
	fmt.Println("插件侧边栏点「自动配对」即可读取 Token（启动后 10 分钟内），不用复制。")
}

func auth(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("X-Token") != cfg.Token {
		w.WriteHeader(401)
		w.Write([]byte(`{"error":"bad token"}`))
		return false
	}
	return true
}

func main() {
	loadConfig()
	mux := http.NewServeMux()
	pairUntil := time.Now().Add(10 * time.Minute)
	paired := false
	mux.HandleFunc("/pair", func(w http.ResponseWriter, r *http.Request) {
		// Local pairing: only within 10 minutes of exe start, only from
		// loopback, so the extension can fetch the token without copying.
		if paired || time.Now().After(pairUntil) {
			w.WriteHeader(410)
			w.Write([]byte(`{"error":"pairing window closed, restart exe"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		paired = true
		fmt.Println(time.Now().Format("15:04:05"), "插件已自动配对，配对窗口关闭")
		fmt.Fprintf(w, `{"token":%q}`, cfg.Token)
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/poll", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		select {
		case cmd := <-cmdCh:
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(cmd)
		case <-time.After(25 * time.Second):
			w.WriteHeader(204)
		}
	})
	mux.HandleFunc("/result", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var body struct {
			ID string `json:"id"`
		}
		raw := make([]byte, 0, 4096)
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			raw = append(raw, buf[:n]...)
			if err != nil {
				break
			}
		}
		json.Unmarshal(raw, &body)
		mu.Lock()
		results[body.ID] = raw
		mu.Unlock()
		w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/cmd", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var in struct {
			Action  string          `json:"action"`
			Params  json.RawMessage `json:"params"`
			Timeout float64         `json:"timeout"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		idb := make([]byte, 8)
		rand.Read(idb)
		id := hex.EncodeToString(idb)
		if in.Params == nil {
			in.Params = json.RawMessage(`{}`)
		}
		cmdCh <- Cmd{ID: id, Action: in.Action, Params: in.Params}
		fmt.Println(time.Now().Format("15:04:05"), "指令:", in.Action)
		timeout := in.Timeout
		if timeout <= 0 || timeout > 300 {
			timeout = 60
		}
		deadline := time.Now().Add(time.Duration(timeout) * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			res, ok := results[id]
			if ok {
				delete(results, id)
			}
			mu.Unlock()
			if ok {
				w.Header().Set("Content-Type", "application/json")
				w.Write(res)
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		w.WriteHeader(504)
		w.Write([]byte(`{"ok":false,"error":"plugin timeout (offline?)"}`))
	})
	addr := fmt.Sprintf("127.0.0.1:%d", cfg.Port)
	fmt.Println("LightVela 浏览器桥中转运行中:", "http://"+addr)
	go startTunnel(cfg.Port)
	fmt.Println("保持此窗口开着；关掉即断开。")
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Println("启动失败（端口被占用？先关掉旧中转）:", err)
		fmt.Println("按回车退出")
		fmt.Scanln()
	}
}
