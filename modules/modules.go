// Package modules 汇总框架内置模块。每个内置模块在自己的 init() 里调用 core.RegisterBuiltin，
// 并在此文件加一行空导入，例如：
//
//	_ "nexadmin/modules/system/user"
//
// 这样 core 不需要反向依赖 modules（避免循环引用），main.go 也不用改。
package modules

import (
	_ "nextgrain--git/modules/about"
	_ "nextgrain--git/modules/ai"
	_ "nextgrain--git/modules/apimonitor"
	_ "nextgrain--git/modules/cachemonitor"
	_ "nextgrain--git/modules/clienterror"
	_ "nextgrain--git/modules/dashboard"
	_ "nextgrain--git/modules/exportcenter"
	_ "nextgrain--git/modules/file"
	_ "nextgrain--git/modules/log"
	_ "nextgrain--git/modules/message"
	_ "nextgrain--git/modules/notice"
	_ "nextgrain--git/modules/online"
	_ "nextgrain--git/modules/openapi"
	_ "nextgrain--git/modules/plugin"
	_ "nextgrain--git/modules/profile"
	_ "nextgrain--git/modules/recycle"
	_ "nextgrain--git/modules/region"
	_ "nextgrain--git/modules/servermonitor"
	_ "nextgrain--git/modules/sso"
	_ "nextgrain--git/modules/system/backup"
	_ "nextgrain--git/modules/system/config"
	_ "nextgrain--git/modules/system/dept"
	_ "nextgrain--git/modules/system/dict"
	_ "nextgrain--git/modules/system/menu"
	_ "nextgrain--git/modules/system/post"
	_ "nextgrain--git/modules/system/role"
	_ "nextgrain--git/modules/system/tenant"
	_ "nextgrain--git/modules/system/user"
)
