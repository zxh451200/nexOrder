package docprint

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"nextorder--git/core/config"
)

// EnvFont 指定中文字体（TTF）路径，优先级最高。
const EnvFont = "NEXADMIN_BIZ_PDF_FONT"

// fontConfig 是业务侧配置：core/config 是强结构体，未知的 YAML key 会被静默丢弃，
// 所以业务配置必须由本包自己读（框架没有「业务自定义配置节」的扩展点）。
// 约定写在 config/config.yaml：
//
//	biz:
//	  print:
//	    pdf_font: D:/fonts/NotoSansSC.ttf
type fontConfig struct {
	Biz struct {
		Print struct {
			PDFFont string `yaml:"pdf_font"`
		} `yaml:"print"`
	} `yaml:"biz"`
}

// FontPath 按「环境变量 > config/config.yaml」的顺序找一份能用中文的 TTF。
//
// 中文是这条链路的硬门槛：gopdf 只接受 TTF（思源黑体的 OTF 版会报 Unrecognized format），
// 而 PDF 默认字体（Helvetica 一族）没有 CJK 字形，直接印中文会变成一片方块。
// 字体文件不进仓库：单文件 10~20MB 会把仓库撑大，且 OFL 的 Reserved Font Name 条款
// 要求改名后才能再分发，随源码打包并不是「免费可用」。
//
// 找不到时返回可读错误（说明该设哪个环境变量），不 panic、也不静默出方块。
func FontPath(cfg *config.Config) (string, error) {
	var tried []string
	if p := strings.TrimSpace(os.Getenv(EnvFont)); p != "" {
		tried = append(tried, p)
		if ok, reason := usableTTF(p); ok {
			return p, nil
		} else if reason != "" {
			tried = append(tried, reason)
		}
	}
	if p := fontFromConfig(cfg); p != "" {
		tried = append(tried, p)
		if ok, reason := usableTTF(p); ok {
			return p, nil
		} else if reason != "" {
			tried = append(tried, reason)
		}
	}
	var b strings.Builder
	b.WriteString("未找到可用于中文的 TTF 字体，无法生成含中文的 PDF。")
	b.WriteString("请任选一种方式提供字体：")
	b.WriteString("① 环境变量 " + EnvFont + "=<字体.ttf 的绝对路径>；")
	b.WriteString("② config/config.yaml 里写 biz.print.pdf_font: <字体.ttf 的绝对路径>。")
	b.WriteString("字体需为 TrueType（.ttf）且含 CJK 字形，例如 Noto Sans SC / 思源黑体的 TTF 版；")
	b.WriteString("OTF、.ttc 与 PDF 内置的 Helvetica 都不行（gopdf 只解析 TTF，内置字体没有中文字形）。")
	if len(tried) > 0 {
		b.WriteString("本次尝试过：" + strings.Join(tried, "；"))
	}
	return "", fmt.Errorf("%w %s", ErrNoFont, b.String())
}

// usableTTF 判断路径是不是一份能用的 TTF；reason 只在「存在但不是 TTF」时给出人话说明。
func usableTTF(p string) (bool, string) {
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		return false, ""
	}
	ext := strings.ToLower(filepath.Ext(p))
	if ext != ".ttf" {
		return false, fmt.Sprintf("%s 不是 .ttf（gopdf 只支持 TrueType）", p)
	}
	return true, ""
}

// fontFromConfig 从用户配置文件里读业务字体路径。读不到就返回空串：
// 配置里没有这一节是常态，不该因此报错。
func fontFromConfig(cfg *config.Config) string {
	paths := []string{}
	if cfg != nil {
		if p := strings.TrimSpace(cfg.UserConfigPath); p != "" {
			paths = append(paths, p)
		}
		if d := strings.TrimSpace(cfg.DataDir); d != "" {
			paths = append(paths, filepath.Join(d, "config", "config.yaml"))
		}
	}
	paths = append(paths, filepath.Join("config", "config.yaml"))
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var fc fontConfig
		if err := yaml.Unmarshal(raw, &fc); err != nil {
			continue
		}
		if v := strings.TrimSpace(fc.Biz.Print.PDFFont); v != "" {
			return v
		}
	}
	return ""
}

// isNoFont 供 handler 判断「这是配置缺失，不是渲染 bug」。
func isNoFont(err error) bool { return errors.Is(err, ErrNoFont) }
