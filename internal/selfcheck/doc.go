// Package selfcheck 是仓库资产一致性门禁（仅测试，无生产代码）：
// 校验「业务模块目录 ↔ modules.go 空导入」双向一致、模块注册与命名、
// 四引擎业务迁移文件集与编号一致、迁移不含 DML、前端页面均有 route.tsx、
// 后端取数源注册表 ↔ 前端 mock 三元组一致、业务模块均有同名前端页面（菜单宿主 / 调度宿主模块豁免同名页面）、
// 业务路由 method+path 跨模块唯一、业务权限码前缀 = 模块名 / 全局唯一 / 不与内置重名、
// 前端页面/桩的一级接口前缀 ⊆ 后端已注册路由、
// 页面调用的接口都有对应的 *.mock.ts 桩路由（P0 全量走 mock，避免运行时 404）、
// 用户区后端语言包 config/locales/{zh-CN,en-US}.yaml 键集合一致。
// 小程序（uni-app，miniapp/）pages.json ↔ *.vue 双向一致、tabBar 指向已声明页面、api 一级前缀 ⊆ 后端路由。
// 小程序 api 层每个导出函数都有 mock 分支、引用的 mock 助手均有定义、mock.ts 无死导出。
// 小程序 labels.ts 的状态/等级标签 ↔ 后端 alarm/patrol/bpmn/aimodel 常量枚举一致。
// 后端标准点表库（internal/x/point.Library）分组 ↔ 设备页 mock 桩（/devices/points/library）一致。
// 改动资产后跑 `go test ./internal/selfcheck/...` 即可。
package selfcheck
