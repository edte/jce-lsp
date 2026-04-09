# jce-lsp

JCE (TAF IDL) 语言的 LSP 实现，为编辑器提供智能编辑支持。

## 安装

```bash
go install github.com/edte/jce-lsp@latest
```

或从源码构建：

```bash
git clone https://github.com/edte/jce-lsp
cd jce-lsp
go install .
```

## 编辑器配置

### Neovim

`~/.config/nvim/ftdetect/filetype.lua`:
```lua
vim.filetype.add({ extension = { jce = "jce" } })
```

`~/.config/nvim/ftplugin/jce.lua`:
```lua
vim.lsp.start({
    name = "jce-lsp",
    cmd = { "jce-lsp" },
    root_dir = vim.fs.root(0, { ".git" }) or vim.fn.getcwd(),
})
```

### VS Code

安装 [Generic LSP Client](https://marketplace.visualstudio.com/items?itemName=llvm-vs-code-extensions.vscode-clangd) 或使用内置的 LSP 配置。

**方式 1：使用 [glspc](https://marketplace.visualstudio.com/items?itemName=AhmedMahmoud.generic-lsp-client) 插件**

1. 安装插件 `Generic LSP Client`
2. 在 `.vscode/settings.json` 中添加：

```json
{
    "glspc.serverCommand": "jce-lsp",
    "glspc.languageId": "jce",
    "glspc.fileExtensions": [".jce"]
}
```

**方式 2：使用 [vscode-languageclient](https://marketplace.visualstudio.com/items?itemName=AhmedMahmoud.generic-lsp-client) 自定义插件**

创建 `.vscode/settings.json`：

```json
{
    "files.associations": {
        "*.jce": "jce"
    }
}
```

然后创建一个最小的 VS Code 扩展，或者直接使用 **方式 3**。

**方式 3：使用 [lsp-client](https://marketplace.visualstudio.com/items?itemName=nicolo-ribaudo.lsp-client) 插件（推荐）**

1. 在 VS Code 中安装 `LSP Client` 插件 (by nicolo-ribaudo)
2. 在 `.vscode/settings.json` 中添加：

```json
{
    "lsp-client.serverCommands": {
        "jce": {
            "command": "jce-lsp",
            "fileExtensions": [".jce"]
        }
    }
}
```

3. 打开 `.jce` 文件即可

### JetBrains (IntelliJ / GoLand / CLion)

JetBrains IDE 通过 [LSP API](https://plugins.jetbrains.com/docs/intellij/language-server-protocol.html) 支持自定义 LSP 服务器。

**方式 1：使用内置 LSP 支持（2023.2+）**

1. 打开 `Settings` → `Languages & Frameworks` → `Language Servers`
2. 点击 `+` 添加新的 LSP 配置：
   - **Name**: `JCE`
   - **Command**: `jce-lsp`（确保在 PATH 中）
   - **File type mappings**: 添加 `*.jce`
3. 点击 `OK` 保存
4. 打开任意 `.jce` 文件，LSP 功能自动激活

**方式 2：使用 [LSP Support](https://plugins.jetbrains.com/plugin/21792-lsp-support) 插件**

1. 安装插件：`Settings` → `Plugins` → 搜索 `LSP Support` → 安装
2. 配置：`Settings` → `Languages & Frameworks` → `LSP Support`
3. 添加：
   - **Executable**: `jce-lsp`
   - **Extension**: `.jce`
4. 重启 IDE

### Sublime Text

使用 [LSP](https://packagecontrol.io/packages/LSP) 插件：

1. 安装 `LSP` 包（Package Control）
2. 打开 `Preferences` → `Package Settings` → `LSP` → `Settings`
3. 添加 client 配置：

```json
{
    "clients": {
        "jce-lsp": {
            "enabled": true,
            "command": ["jce-lsp"],
            "selector": "source.jce",
            "schemes": ["file"]
        }
    }
}
```

4. 创建 JCE 语法定义（可选，用于 selector 匹配）：`Preferences` → `Browse Packages` → 创建 `JCE/jce.sublime-syntax`：

```yaml
%YAML 1.2
---
name: JCE
file_extensions: [jce]
scope: source.jce
contexts:
  main: []
```

### Emacs

使用 [lsp-mode](https://emacs-lsp.github.io/lsp-mode/) 或 [eglot](https://github.com/joaotavora/eglot)：

**eglot（Emacs 29+ 内置）：**

```elisp
(add-to-list 'auto-mode-alist '("\\.jce\\'" . prog-mode))
(with-eval-after-load 'eglot
  (add-to-list 'eglot-server-programs
               '(("\\.jce\\'" . prog-mode) . ("jce-lsp"))))
```

**lsp-mode：**

```elisp
(add-to-list 'auto-mode-alist '("\\.jce\\'" . prog-mode))
(with-eval-after-load 'lsp-mode
  (lsp-register-client
   (make-lsp-client
    :new-connection (lsp-stdio-connection "jce-lsp")
    :activation-fn (lsp-activate-on "\\.jce\\'")
    :server-id 'jce-lsp)))
```

### Helix

在 `~/.config/helix/languages.toml` 中添加：

```toml
[[language]]
name = "jce"
scope = "source.jce"
file-types = ["jce"]
language-servers = ["jce-lsp"]

[language-server.jce-lsp]
command = "jce-lsp"
```

## 命令行参数

```
jce-lsp [flags]

  -v, -version    打印版本号
  -verbose N      日志级别 (0=关闭, 1=info, 2=debug)
  -strict         启用严格诊断 (字段 ID 间隔、空 struct 等)
```

## 功能

### 语言功能

| 功能 | 说明 |
|------|------|
| **语义高亮** | 18 种 token 类型，区分 struct/enum/interface/field/method/parameter/modifier 等 |
| **代码补全** | 上下文感知：顶层补全 module，module 内补全 struct/enum，struct 内补全类型和 tag ID |
| **悬停信息** | 类型签名、字段列表、注释、跨文件来源提示 |
| **跳转定义** | 支持跳到 struct/enum/const 定义，`#include` 文件跳转 |
| **类型定义跳转** | 光标在字段名上时跳到其类型的定义 |
| **查找引用** | 查找所有使用某类型/符号的位置 |
| **符号重命名** | 跨文件重命名，支持 qualified name (Module::Type) |
| **文档大纲** | 层级结构展示所有符号 |
| **工作区符号搜索** | 模糊匹配 + `#struct`/`#enum`/`#field` 等 kind 过滤 |
| **签名帮助** | interface 方法的参数提示 |
| **代码折叠** | module/struct/enum/interface/block comment 自动折叠 |
| **文档高亮** | 光标所在符号的所有出现位置高亮 |
| **选区范围** | 智能扩展/收缩选区 |
| **文档链接** | `#include` 路径可点击跳转 |
| **include 路径补全** | `#include "` 后自动补全项目中的 .jce 文件 |

### 格式化

| 功能 | 说明 |
|------|------|
| **全文格式化** | 字段对齐、缩进规范化 |
| **选区格式化** | 只格式化选中区域 |
| **输入时格式化** | 输入 `;` 或 `}` 时自动格式化 |
| **const 对齐** | 多个连续 const 的类型和名称列对齐 |
| **保留空行** | 同类型声明之间的空行保留 |

### 诊断

| 检查 | 级别 | 默认 |
|------|------|------|
| 语法错误 | Error | 开启 |
| 重复字段 ID | Error | 开启 |
| 字段 ID 超范围 (0-255) | Error | 开启 |
| 未定义类型引用 | Error | 开启 |
| include 文件不存在 | Error | 开启 |
| enum 值重复 | Error | 开启 |
| 默认值类型不匹配 | Warning | 开启 |
| 嵌套泛型过深 (>4 层) | Warning | 开启 |
| 未使用的 include | Hint | 开启 |
| 字段 ID 不连续 | Warning | `--strict` |
| 空 struct | Warning | `--strict` |
| 空 enum | Warning | `--strict` |

### 快速修复 (Code Action)

| 修复 | 触发条件 |
|------|---------|
| 添加 `#include` | 未定义类型 → 自动找到定义文件并添加 include |
| 创建 struct 骨架 | 未定义类型 → 在当前 module 创建新 struct |
| 修复重复字段 ID | 重复 ID → 改为下一个可用 ID |
| 重排字段 ID | ID 不连续 → 重排为 0, 1, 2, ... |
| 移除未使用 include | 未使用的 include → 删除 |
| 添加模板字段 | 空 struct → 插入模板字段 |

### Code Lens

| 信息 | 位置 |
|------|------|
| N references | struct/enum/interface/const 上方 (>0 时显示) |
| N fields | struct 上方 |
| N operations | interface 上方 |

### Inlay Hint

| 提示 | 位置 |
|------|------|
| `tag N` | 字段名后，显示字段 ID |
| `= N` | 未显式赋值的 enum 成员后，显示隐式值 |
| `in:` / `out:` | 操作参数前，显示参数方向 |

### 工作区符号搜索

支持 `#kind` 前缀过滤：

| 查询 | 效果 |
|------|------|
| `User` | 模糊搜索所有顶层符号 |
| `#struct User` | 只搜 struct |
| `#enum` | 列出所有 enum |
| `#field name` | 搜索字段名 |
| `#op get` | 搜索 interface 操作 |
| `#s`、`#e`、`#i`、`#c` | 缩写: struct/enum/interface/const |

## JCE 语法支持

```jce
#include "common.jce"

module MyModule
{
    const int MAX_COUNT = 100;

    enum Status
    {
        ACTIVE = 0,
        INACTIVE = 1
    };

    struct UserInfo
    {
        0 require string name;
        1 require int    age;
        2 optional vector<string> tags;
        3 optional map<string, int> scores;
    };

    interface UserService
    {
        int getUser(long userId, out UserInfo info);
        void updateUser(UserInfo info);
    };
};
```

支持的语法元素：module、struct、enum、interface、const、`#include`、`//` 和 `/* */` 注释、基本类型、容器类型 (vector/map)、unsigned 类型、字段修饰符 (require/optional/key/routekey)、参数方向 (out)、默认值、qualified name (Module::Type)。

## 项目结构

```
├── main.go              # 入口，命令行参数
├── parser/
│   ├── lexer.go         # 词法分析
│   ├── parser.go        # 语法分析 → AST
│   └── ast.go           # AST 节点定义
├── workspace/
│   ├── document.go      # 文档生命周期
│   ├── index.go         # 符号索引 (3 级索引: byURI/byName/typeRefs)
│   └── project.go       # 多文件项目管理, #include 解析
├── protocol/
│   ├── handler.go       # LSP 初始化, 能力声明
│   ├── document.go      # 文档同步 + 12 种诊断检查
│   ├── completion.go    # 上下文感知补全
│   ├── hover.go         # 悬停信息 + 跨文件来源
│   ├── definition.go    # 定义跳转
│   ├── type_definition.go  # 类型定义跳转
│   ├── references.go    # 查找引用
│   ├── rename.go        # 跨文件重命名
│   ├── semantic_tokens.go  # 语义高亮 (18 种 token + delta)
│   ├── formatting.go    # 格式化 (全文/选区/输入时)
│   ├── code_action.go   # 6 种快速修复
│   ├── codelens.go      # 引用计数/字段数/操作数
│   ├── inlay_hint.go    # 内联提示
│   └── ...              # 其他 LSP handler
└── testdata/
    ├── test.jce
    └── include_test.jce
```

## 测试

```bash
go test ./... -v    # 79 个测试
```

## 技术栈

- Go
- GLSP v0.2.2 (LSP 3.16)
- stdio 传输

## License

MIT
