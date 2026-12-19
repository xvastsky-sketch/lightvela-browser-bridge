package main

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
)

func startTunnel(port int) {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	name := "cloudflared"
	if runtime.GOOS == "windows" {
		name = "cloudflared.exe"
	}
	bin := filepath.Join(dir, name)
	if _, err := os.Stat(bin); err != nil {
		if p, err := exec.LookPath(name); err == nil {
			bin = p
		} else {
			fmt.Println("首次运行：下载 cloudflared ...")
			url := "https://github.com/cloudflare/cloudflared/releases/latest/download/" + "cloudflared-windows-amd64.exe"
			resp, err := http.Get(url)
			if err != nil {
				fmt.Println("下载失败，可手动装 cloudflared 后重启:", err)
				return
			}
			defer resp.Body.Close()
			f, err := os.Create(bin)
			if err != nil {
				fmt.Println("保存失败:", err)
				return
			}
			io.Copy(f, resp.Body)
			f.Close()
			fmt.Println("cloudflared 下载完成")
		}
	}
	if cfg.TunnelToken != "" && cfg.PublicURL != "" {
		skill := fmt.Sprintf(skillTemplate, cfg.PublicURL, cfg.Token)
		out := filepath.Join(dir, "lightvela-skill-ready.md")
		os.WriteFile(out, []byte(skill), 0600)
		fmt.Println("固定隧道模式:", cfg.PublicURL, "（技能文件地址永久不变，只发一次）")
		cmd := exec.Command(bin, "tunnel", "run", "--token", cfg.TunnelToken)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Println("固定隧道退出:", err)
		}
		return
	}
	cmd := exec.Command(bin, "tunnel", "--url", fmt.Sprintf("http://127.0.0.1:%d", port))
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		fmt.Println("隧道启动失败:", err)
		return
	}
	re := regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)
	sc := bufio.NewScanner(stderr)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		if m := re.FindString(sc.Text()); m != "" {
			skill := fmt.Sprintf(skillTemplate, m, cfg.Token)
			out := filepath.Join(dir, "lightvela-skill-ready.md")
			os.WriteFile(out, []byte(skill), 0600)
			fmt.Println()
			fmt.Println("=== 隧道已通（免费，无需域名；重启地址会变）===")
			fmt.Println("地址:", m)
			fmt.Println("技能文件已生成:", out)
			fmt.Println("把该文件内容发给你的 LightVela Bot 创建技能，即可让它操作浏览器。")
			fmt.Println()
		}
	}
}

const skillTemplate = "# 技能：操作用户浏览器（Browser Bridge）\n\n" +
	"当用户要求打开网页、查看当前页面、点击、输入、截图等浏览器操作时，使用本技能。\n" +
	"你通过 HTTP 调用用户电脑上的中转服务，指令由浏览器插件在用户 Chrome 中执行。\n\n" +
	"## 调用方式\nPOST %s/cmd\nHeader: X-Token: %s\nHeader: Content-Type: application/json\n" +
	"Body: {\"action\": \"<动作>\", \"params\": {...}, \"timeout\": 60}\n" +
	"返回: {\"ok\": true, \"result\": {...}} 或 {\"ok\": false, \"error\": \"原因\"}\n\n" +
	"## 动作清单\n- tabs.list {} / tabs.open {\"url\":\"...\"} / tabs.close {\"tabId\":123}\n" +
	"- navigate {\"url\":\"...\"} / snapshot {} / click {\"text\":\"按钮文字\"}\n" +
	"- type {\"selector\":\"#input\",\"text\":\"...\",\"enter\":true}\n" +
	"- scroll {\"dy\":600} / screenshot {} / wait {\"ms\":1500}\n\n" +
	"## 工作流程\n1. 先 tabs.list 或 snapshot 看清现状，不要盲点。\n" +
	"2. 每次动作后 snapshot 复核。\n" +
	"3. 提交、付款、删除、发送等不可逆动作先向用户确认。\n" +
	"4. ok=false 时把 error 原样告诉用户，重试不超过 2 次。\n" +
	"5. 连接失败时提示用户检查插件与隧道程序是否在运行，不自造结果。\n"
