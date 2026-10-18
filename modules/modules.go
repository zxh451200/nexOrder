// Package modules 汇总框架内置模块。每个内置模块在自己的 init() 里调用 core.RegisterBuiltin，
// 并在此文件加一行空导入，例如：
//
//	_ "nexadmin/modules/system/user"
//
// 这样 core 不需要反向依赖 modules（避免循环引用），main.go 也不用改。
package modules

import (
	_ "nextorder--git/modules/about"
	_ "nextorder--git/modules/ai"
	_ "nextorder--git/modules/apimonitor"
	_ "nextorder--git/modules/cachemonitor"
	_ "nextorder--git/modules/clienterror"
	_ "nextorder--git/modules/dashboard"
	_ "nextorder--git/modules/exportcenter"
	_ "nextorder--git/modules/file"
	_ "nextorder--git/modules/log"
	_ "nextorder--git/modules/message"
	_ "nextorder--git/modules/notice"
	_ "nextorder--git/modules/online"
	_ "nextorder--git/modules/openapi"
	_ "nextorder--git/modules/plugin"
	_ "nextorder--git/modules/profile"
	_ "nextorder--git/modules/recycle"
	_ "nextorder--git/modules/region"
	_ "nextorder--git/modules/servermonitor"
	_ "nextorder--git/modules/sso"
	_ "nextorder--git/modules/system/backup"
	_ "nextorder--git/modules/system/config"
	_ "nextorder--git/modules/system/dept"
	_ "nextorder--git/modules/system/dict"
	_ "nextorder--git/modules/system/menu"
	_ "nextorder--git/modules/system/post"
	_ "nextorder--git/modules/system/role"
	_ "nextorder--git/modules/system/tenant"
	_ "nextorder--git/modules/system/user"
)
