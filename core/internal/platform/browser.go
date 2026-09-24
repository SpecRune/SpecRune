package platform

import "errors"

// ErrNoBrowser 表示找不到可用的浏览器启动器。
//
// 定义必须放在无 build tag 的文件里：OpenURL 的平台实现分散在
// windows / darwin / unix / other 四组 build tag 之后，任何一组都不该
// 重复定义这个变量——否则 tag 组合一旦有缝（此前 linux/BSD 正好漏掉），
// 就会出现 undefined: ErrNoBrowser 的构建断裂。
var ErrNoBrowser = errors.New("specrune: 找不到可用的浏览器启动器")
