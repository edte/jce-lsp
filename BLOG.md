# 给 JCE 写了个 LSP，编辑体验直接起飞

## 背景

写 JCE（TAF IDL）文件的时候，体验一直很原始——没有补全、没有跳转、没有错误提示，全靠肉眼看。字段 ID 写重了？类型名拼错了？include 路径不对？只有编译的时候才知道。

所以我写了 **jce-lsp**，一个完整的 JCE Language Server，让 Neovim / VS Code / JetBrains 都能获得 IDE 级别的 JCE 编辑体验。

项目地址：https://github.com/edte/jce-lsp

## 30 秒装起来

```bash
go install github.com/edte/jce-lsp@latest
```

Neovim 用户加两个文件就行：

```lua
-- ~/.config/nvim/ftdetect/filetype.lua
vim.filetype.add({ extension = { jce = "jce" } })

-- ~/.config/nvim/ftplugin/jce.lua
vim.lsp.start({
    name = "jce-lsp",
    cmd = { "jce-lsp" },
    root_dir = vim.fs.root(0, { ".git" }) or vim.fn.getcwd(),
})
```

打开 `.jce` 文件，完事。

## 能干什么

### 智能补全

输入时自动提示关键字、类型、已定义的 struct/enum，还会根据上下文过滤：

- 在 module 里只提示 `struct`、`enum`、`interface`、`const`
- 在 struct 里自动提示下一个字段 ID 和类型
- 输入 `#include "` 自动补全项目里的 `.jce` 文件路径

### 实时诊断

保存即检查，不用等编译：

- 字段 ID 重复 → 红色错误
- 引用了不存在的类型 → 红色错误
- include 的文件找不到 → 红色错误
- enum 值重复 → 红色错误
- 字段 ID 超出 0-255 范围 → 红色错误
- 默认值和类型不匹配 → 黄色警告
- 未使用的 include → 灰色提示

每个错误都有**一键修复**：未定义类型可以自动添加 `#include` 或直接创建 struct 骨架；重复 ID 可以一键改为下一个可用值。

### 跳转和引用

- `gd` 跳转到 struct/enum/const 的定义，支持跨文件
- `gr` 查找所有引用位置
- hover（按 `K`）显示类型签名、字段列表、关联注释
- 跨文件类型会提示来自哪个 `.jce` 文件

### 语义高亮

不是简单的正则匹配，而是基于 AST 的精确着色：

- struct 名、enum 名、interface 名各有独立颜色
- `require`/`optional` 等修饰符和 `struct`/`module` 等关键字用不同颜色
- 字段名、方法名、参数名、enum 成员名都能区分
- 内置类型（int/string/vector）有特殊标记

共 18 种 token 类型 + 6 种修饰符，比 treesitter 还细。

### 格式化

一键格式化整个文件，自动对齐字段：

格式化前：
```jce
module M{
struct User{
0 require string name;
1 optional int age;
10 optional vector<string> tags;
};
const int MAX=100;
const string VERSION="1.0";
};
```

格式化后：
```jce
module M
{
    struct User
    {
         0 require  string         name;
         1 optional int            age;
        10 optional vector<string> tags;
    };
    const int    MAX     = 100;
    const string VERSION = "1.0";
};
```

字段 ID、修饰符、类型、名称四列自动对齐，连续的 const 也会列对齐。

### 重命名

`F2` 重命名一个类型，所有文件里的引用同步更新，包括 `Module::Type` 这种限定名引用。

### Code Lens

struct 上方显示引用数和字段数，interface 上方显示操作数，一眼看清结构：

```
2 references | 6 fields
struct UserInfo
{
    ...
};
```

### 其他

- **代码折叠** — module/struct/enum/interface 自动折叠
- **文档大纲** — 层级结构快速导航
- **Inlay Hint** — 字段名后显示 tag ID，enum 成员显示隐式值，参数显示 in/out 方向
- **工作区符号搜索** — 模糊匹配，支持 `#struct`、`#enum` 等 kind 过滤
- **选区范围** — 智能扩展/收缩选区
- **签名帮助** — interface 方法的参数提示

## 其他编辑器

### VS Code

安装 [Generic LSP Client (v2)](https://marketplace.visualstudio.com/items?itemName=zsol.vscode-glspc) 插件，配置：

```json
{
    "glspc.server.command": "jce-lsp",
    "glspc.server.languageId": ["jce"],
    "files.associations": { "*.jce": "jce" }
}
```

### JetBrains

需要写一个最小的 LSP 插件（约 20 行 Kotlin），详见 [README](https://github.com/edte/jce-lsp#jetbrains-goland--intellij-idea--clion)。

### Helix / Sublime / Emacs

都支持，配置方式见 [README](https://github.com/edte/jce-lsp#编辑器配置)。

## 技术细节

整个项目用 Go 写，约 9000 行代码，79 个测试：

```
jce-lsp/
├── parser/     # 手写的词法分析 + 递归下降语法分析 → AST
├── workspace/  # 文档管理 + 三级符号索引（byURI/byName/typeRefs）
├── protocol/   # 28 个 LSP handler
└── main.go     # 入口，18 行
```

- **Parser**：手写 lexer + recursive descent parser，支持错误恢复，不会因为一个语法错误整个文件挂掉
- **符号索引**：三级索引结构，按 URI 查、按名字查、按类型引用查，跨文件秒查
- **多文件**：自动递归解析 `#include`，跨文件跳转和引用都是开箱即用
- **语义高亮增量更新**：编辑时只发送差异（SemanticTokensDelta），大文件不卡

命令行参数：

```
jce-lsp -v          # 查看版本
jce-lsp -verbose 2  # debug 日志
jce-lsp -strict     # 启用严格诊断（字段 ID 间隔、空 struct 等）
```

## 总结

| 指标 | 数值 |
|------|------|
| 代码量 | ~9000 行 Go |
| 测试 | 79 个 |
| LSP handler | 28 个 |
| 诊断检查 | 12 种 |
| 快速修复 | 6 种 |
| 语义 token 类型 | 18 种 |
| 支持编辑器 | 6 种 |
| 二进制大小 | ~7 MB |
| 启动时间 | < 100ms |

项目地址：https://github.com/edte/jce-lsp

`go install` 一行装好，3 行配置用起来。有问题欢迎提 issue。
