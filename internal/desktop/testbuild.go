package desktop

// testBuild 是"测试版构建"标记，构建时经 ldflags 注入：
//
//	go build -ldflags "-X github.com/wt68/runcode/internal/desktop.testBuild=1"
//
// （打包走 scripts/build-desktop.sh --test，它会连同品牌 ldflags 一起配好。）
// 仅测试版存在的功能以它为总开关：上下文审核（正式包拒绝开启/不渲染入口/不接观测器），
// 以及浏览器自动化默认开启（默认绑定 http://127.0.0.1:8765；RUNCODE_BROWSER_AUTO=0 仍可关掉）。
// 正式包不注入——这些能力整体不存在，而不是"藏起来"。
var testBuild = ""

// IsTestBuild reports whether this binary was built as a 测试版 (ldflags-injected).
func IsTestBuild() bool { return testBuild != "" }
